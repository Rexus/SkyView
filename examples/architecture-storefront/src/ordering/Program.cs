// SPDX-License-Identifier: MIT

using System.Net;
using System.Net.Http.Headers;
using System.Text.Json;
using System.Text.RegularExpressions;
using Microsoft.AspNetCore.Http.Features;
using Storefront.Ordering;

const int maxBody = 8192;
var orderPath = OperationPath(
    Setting("STOREFRONT_ORDERING_CONTRACT", "generated/aac/ordering/openapi.json"), "acceptOrder", "post", "201");
var eventPath = OperationPath(
    Setting("STOREFRONT_GATEWAY_CONTRACT", "generated/aac/gateway/openapi.json"), "receiveOrderAccepted", "post", "204");
var listener = Setting("STOREFRONT_ORDERING_LISTEN", "127.0.0.1:48952");
var listenParts = listener.Split(':');
if (listenParts.Length != 2 || !IPAddress.TryParse(listenParts[0], out var listenAddress) ||
    listenAddress.AddressFamily != System.Net.Sockets.AddressFamily.InterNetwork || listenAddress.ToString() != listenParts[0] ||
    !ushort.TryParse(listenParts[1], out var listenPort) || listenPort == 0 || listenPort.ToString() != listenParts[1])
{
    throw new ArgumentException("STOREFRONT_ORDERING_LISTEN requires a literal IPv4 address and port");
}

var eventOrigin = Setting("STOREFRONT_EVENT_ORIGIN", "http://127.0.0.1:48953");
if (!Uri.TryCreate(eventOrigin, UriKind.Absolute, out var eventBase) || eventBase.Scheme != "http" ||
    eventBase.UserInfo.Length != 0 || eventBase.AbsolutePath != "/" || eventBase.Query.Length != 0 || eventBase.Fragment.Length != 0 ||
    !eventOrigin.StartsWith("http://", StringComparison.Ordinal) ||
    !eventOrigin[7..].TrimEnd('/').EndsWith(":" + eventBase.Port, StringComparison.Ordinal))
{
    throw new ArgumentException("STOREFRONT_EVENT_ORIGIN requires a plain HTTP origin with an explicit port");
}

var eventTarget = new Uri(eventBase, eventPath);
var store = new ReceiptStore(Setting("STOREFRONT_RECEIPT_DIR"));
using var events = new HttpClient(new HttpClientHandler { AllowAutoRedirect = false, UseProxy = false })
{
    Timeout = TimeSpan.FromSeconds(3)
};
// This local example uses one Ordering process per receipt store. Serialize
// submissions so retries cannot concurrently publish the same receipt event.
using var activeSubmission = new SemaphoreSlim(1);
var builder = WebApplication.CreateSlimBuilder();
builder.WebHost.ConfigureKestrel(server =>
{
    server.Listen(listenAddress, listenPort);
    server.Limits.MaxRequestBodySize = maxBody;
    server.Limits.RequestHeadersTimeout = TimeSpan.FromSeconds(3);
});
var app = builder.Build();
app.Run(async context =>
{
    var request = context.Request;
    var rawPath = context.Features.Get<IHttpRequestFeature>()?.RawTarget?.Split('?', 2)[0];
    if (rawPath != orderPath)
    {
        context.Response.StatusCode = StatusCodes.Status404NotFound;
        return;
    }
    if (!HttpMethods.IsPost(request.Method))
    {
        context.Response.Headers.Allow = "POST";
        context.Response.StatusCode = StatusCodes.Status405MethodNotAllowed;
        return;
    }

    OrderSubmission? submission = null;
    try
    {
        if (request.HasJsonContentType())
        {
            var bytes = new byte[maxBody + 1];
            var length = await request.Body.ReadAtLeastAsync(bytes, bytes.Length, false, request.HttpContext.RequestAborted);
            if (length <= maxBody)
            {
                submission = ReadSubmission(bytes.AsMemory(0, length));
            }
        }
    }
    catch (JsonException)
    {
        // A malformed JSON input has no ordering side effects.
    }
    if (submission is null)
    {
        context.Response.StatusCode = StatusCodes.Status400BadRequest;
        return;
    }
    var digest = ReceiptStore.KeyDigest(submission.OrderKey);
    var receipt = OrderAcceptance.Prepare(submission, "receipt-" + digest);
    if (receipt is null)
    {
        context.Response.StatusCode = StatusCodes.Status400BadRequest;
        return;
    }

    await activeSubmission.WaitAsync(context.RequestAborted);
    try
    {
        if (!store.TryStore(digest, receipt))
        {
            context.Response.StatusCode = StatusCodes.Status409Conflict;
            return;
        }
        if (!store.WasDelivered(digest))
        {
            using var delivery = new HttpRequestMessage(HttpMethod.Post, eventTarget)
            {
                Content = new ByteArrayContent(JsonSerializer.SerializeToUtf8Bytes(receipt, JsonSerializerOptions.Web))
            };
            delivery.Content.Headers.ContentType = new MediaTypeHeaderValue("application/json");
            using var response = await events.SendAsync(delivery, HttpCompletionOption.ResponseHeadersRead, context.RequestAborted);
            if (response.StatusCode != HttpStatusCode.NoContent)
            {
                context.Response.StatusCode = StatusCodes.Status503ServiceUnavailable;
                return;
            }
            store.RecordDelivery(digest);
        }
        context.Response.StatusCode = StatusCodes.Status201Created;
        await context.Response.WriteAsJsonAsync(receipt, context.RequestAborted);
    }
    catch (Exception failure) when (!context.Response.HasStarted && !context.RequestAborted.IsCancellationRequested &&
        failure is IOException or UnauthorizedAccessException or JsonException or HttpRequestException or OperationCanceledException)
    {
        context.Response.StatusCode = StatusCodes.Status503ServiceUnavailable;
    }
    finally
    {
        activeSubmission.Release();
    }
});
app.Run();

static string Setting(string name, string? fallback = null) =>
    Environment.GetEnvironmentVariable(name) is { Length: > 0 } value ? value :
    fallback ?? throw new ArgumentException($"{name} is required");

static string OperationPath(string path, string operationId, string expectedMethod, string successStatus)
{
    using var file = File.OpenRead(path);
    if (file.Length > 65536)
    {
        throw new InvalidDataException("generated OpenAPI exceeds 64 KiB");
    }
    using var document = JsonDocument.Parse(file);
    if (document.RootElement.GetProperty("openapi").GetString() != "3.1.1")
    {
        throw new InvalidDataException("expected generated OpenAPI 3.1.1");
    }
    string? route = null;
    foreach (var target in document.RootElement.GetProperty("paths").EnumerateObject())
    {
        foreach (var method in target.Value.EnumerateObject())
        {
            if (method.Value.GetProperty("operationId").GetString() != operationId)
            {
                continue;
            }
            if (route is not null || method.Name != expectedMethod ||
                !method.Value.GetProperty("responses").TryGetProperty(successStatus, out _) ||
                (target.Name != "/" && !Regex.IsMatch(target.Name, @"\A/[A-Za-z0-9._~-]+(?:/[A-Za-z0-9._~-]+)*\z")) ||
                target.Name.Split('/').Any(segment => segment is "." or ".."))
            {
                throw new InvalidDataException($"invalid generated route for {operationId}");
            }
            route = target.Name;
        }
    }
    return route ?? throw new InvalidDataException($"missing generated operation {operationId}");
}

static OrderSubmission? ReadSubmission(ReadOnlyMemory<byte> bytes)
{
    using var document = JsonDocument.Parse(bytes);
    var order = document.RootElement;
    if (order.ValueKind != JsonValueKind.Object || order.EnumerateObject().Count() != 3 ||
        !order.TryGetProperty("orderKey", out var key) || key.ValueKind != JsonValueKind.String ||
        !order.TryGetProperty("sku", out var sku) || sku.ValueKind != JsonValueKind.String ||
        !order.TryGetProperty("quantity", out var quantity) || quantity.ValueKind != JsonValueKind.Number ||
        !quantity.TryGetInt64(out var count))
    {
        return null;
    }
    return new OrderSubmission(key.GetString()!, sku.GetString()!, count);
}

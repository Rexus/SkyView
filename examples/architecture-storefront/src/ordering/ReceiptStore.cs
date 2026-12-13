// SPDX-License-Identifier: MIT

using System.Security.Cryptography;
using System.Text;
using System.Text.Json;

namespace Storefront.Ordering;

internal sealed class ReceiptStore
{
    private static readonly JsonSerializerOptions Json = new(JsonSerializerDefaults.Web);
    private readonly string root;

    public ReceiptStore(string directory)
    {
        root = Path.GetFullPath(directory);
        Directory.CreateDirectory(root);
    }

    public static string KeyDigest(string orderKey) =>
        Convert.ToHexStringLower(SHA256.HashData(Encoding.UTF8.GetBytes(orderKey)));

    public bool TryStore(string keyDigest, OrderReceipt receipt)
    {
        var destination = Path.Combine(root, keyDigest + ".json");
        if (File.Exists(destination))
        {
            return Matches(destination, receipt);
        }

        var temporary = Path.Combine(root, "." + Guid.NewGuid().ToString("N") + ".tmp");
        try
        {
            using (var stream = new FileStream(temporary, FileMode.CreateNew, FileAccess.Write, FileShare.None))
            {
                JsonSerializer.Serialize(stream, receipt, Json);
                stream.Flush(flushToDisk: true);
            }

            try
            {
                File.Move(temporary, destination, overwrite: false);
                return true;
            }
            catch (IOException) when (File.Exists(destination))
            {
                return Matches(destination, receipt);
            }
        }
        finally
        {
            File.Delete(temporary);
        }
    }

    public bool WasDelivered(string keyDigest) => File.Exists(DeliveryPath(keyDigest));

    public void RecordDelivery(string keyDigest)
    {
        var path = DeliveryPath(keyDigest);
        if (File.Exists(path))
        {
            return;
        }
        using var stream = new FileStream(path, FileMode.CreateNew, FileAccess.Write, FileShare.None);
        stream.Flush(flushToDisk: true);
    }

    private string DeliveryPath(string keyDigest) => Path.Combine(root, keyDigest + ".delivered");

    private static bool Matches(string path, OrderReceipt expected)
    {
        using var stream = File.OpenRead(path);
        if (stream.Length > 8192)
        {
            throw new IOException("unexpected receipt size");
        }

        return JsonSerializer.Deserialize<OrderReceipt>(stream, Json) == expected;
    }
}

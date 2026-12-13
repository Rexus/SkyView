// SPDX-License-Identifier: MIT

namespace Storefront.Ordering;

public sealed record OrderSubmission(string OrderKey, string Sku, long Quantity);

public sealed record OrderReceipt(string ReceiptId, string OrderKey, string Sku, long Quantity);

public static class OrderAcceptance
{
    // The hosting service persists the candidate before acknowledging or delivering an event.
    public static OrderReceipt? Prepare(OrderSubmission submission, string receiptId)
    {
        if (submission.Quantity <= 0 ||
            string.IsNullOrWhiteSpace(submission.OrderKey) ||
            string.IsNullOrWhiteSpace(submission.Sku) ||
            string.IsNullOrWhiteSpace(receiptId))
        {
            return null;
        }

        return new OrderReceipt(receiptId, submission.OrderKey, submission.Sku, submission.Quantity);
    }
}

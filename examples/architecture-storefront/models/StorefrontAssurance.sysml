// SPDX-License-Identifier: MIT

package StorefrontAssurance {
    private import Storefront::*;

    requirement catalogLookup {
        subject gateway : Gateway;
        require constraint {
            doc /* SHOP-01: For a known SKU, the gateway shall return the catalogue's
                matching title, price in minor currency units and currency to the customer. */
        }
    }

    requirement receiptBeforeAcknowledgment {
        subject ordering : Ordering;
        require constraint {
            doc /* SHOP-02: When the order service accepts an order, it shall store its
                matching receipt before acknowledging acceptance. */
        }
    }

    requirement acceptedEventAfterReceipt {
        subject ordering : Ordering;
        require constraint {
            doc /* SHOP-03: The order service shall publish an OrderAccepted event only
                for a stored receipt with a matching order key, receipt ID, SKU and quantity. */
        }
    }

    requirement rejectNonpositiveQuantity {
        subject ordering : Ordering;
        require constraint {
            doc /* SHOP-04: The order service shall reject an order with a nonpositive
                quantity without storing a receipt. */
        }
    }

    satisfy catalogLookup by storefront.gateway;
    satisfy receiptBeforeAcknowledgment by storefront.orderService;
    satisfy acceptedEventAfterReceipt by storefront.orderService;
    satisfy rejectNonpositiveQuantity by storefront.orderService;

    verification lookupSyntheticEntry {
        subject gateway : Gateway = storefront.gateway;
        objective { verify catalogLookup; }
        doc /* Test the public catalogue API with a seeded SKU. HTTP 200 and the exact
            entry values pass. A second query with an unknown SKU must return 404. */
    }

    verification receiptSurvivesRestart {
        subject ordering : Ordering = storefront.orderService;
        objective { verify receiptBeforeAcknowledgment; }
        doc /* Submit a valid order against the isolated stack. At acknowledgment check
            the order service's private store, then restart it with the same test volume.
            The acknowledged receipt must exist before restart and remain readable after it. */
    }

    verification observeStoredAcceptance {
        subject ordering : Ordering = storefront.orderService;
        objective { verify acceptedEventAfterReceipt; }
        doc /* Test one valid order with the private event receiver connected. Inspect the
            receipt store before releasing event delivery, then query the gateway's status
            endpoint. The accepted event must match all four stored receipt fields. */
    }

    verification refuseZeroQuantity {
        subject ordering : Ordering = storefront.orderService;
        objective { verify rejectNonpositiveQuantity; }
        doc /* Submit quantity zero under a new order key. HTTP 400 and absence of a
            matching receipt in the private store pass. Query status to catch an event
            published for the rejected order during the test run. */
    }
}

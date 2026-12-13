// SPDX-License-Identifier: MIT

package Storefront {
    private import ScalarValues::*;
    private import SkyViewAaC::Core::*;
    private import SkyViewAaC::HTTP::Method;
    private import SkyViewAaC::HTTP::OpenAPIOperation;

    doc /* A synthetic storefront for examining native contracts, service ownership and
        generation. One customer selects a catalogue entry and submits an order. The
        order service retains the receipt and then delivers an acceptance event. */

    item def CatalogQuery {
        attribute sku : String [1];
    }

    item def CatalogEntry {
        attribute sku : String [1];
        attribute title : String [1];
        attribute unitPriceMinor : Integer [1];
        attribute currency : String [1];
    }

    item def OrderSubmission {
        attribute orderKey : String [1];
        attribute sku : String [1];
        attribute quantity : Integer [1];
    }

    item def OrderReceipt {
        attribute receiptId : String [1];
        attribute orderKey : String [1];
        attribute sku : String [1];
        attribute quantity : Integer [1];
    }

    item def OrderAccepted {
        attribute receiptId : String [1];
        attribute orderKey : String [1];
        attribute sku : String [1];
        attribute quantity : Integer [1];
    }

    item def OrderStatusQuery {
        attribute orderKey : String [1];
    }

    port def CatalogProvider {
        doc /* GET with sku in the query. A known sku returns 200 with its selected entry.
            An unknown sku returns 404. */
        in item selection : CatalogQuery [1];
        out item catalogEntry : CatalogEntry [1];
    }

    port def OrderProvider {
        doc /* POST with a JSON order submission. A newly accepted order returns 201 with
            its receipt. A nonpositive quantity returns 400. */
        in item submission : OrderSubmission [1];
        out item receipt : OrderReceipt [1];
    }

    port def AcceptanceReceiver {
        doc /* Private POST carrying one OrderAccepted record as JSON. Return 204 when
            the gateway has recorded the event. */
        in item acceptedOrder : OrderAccepted [1];
    }

    port def StatusProvider {
        doc /* GET with orderKey in the query. Return 200 with the observed event or
            404 while the gateway has no matching event. */
        in item selection : OrderStatusQuery [1];
        out item acceptedOrder : OrderAccepted [1];
    }

    part def Customer {
        port browse : ~CatalogProvider;
        port checkout : ~OrderProvider;
        port observeOrder : ~StatusProvider;
    }

    part def Gateway {
        doc /* Owns the customer-facing API, routes calls to the two service owners and
            retains a local projection of received acceptance events for this run. */
        @Implementation {
            'language' = ImplementationLanguage::go;
            module = "gateway";
            sourcePath = "src/gateway";
        }

        port catalogAPI : CatalogProvider {
            @InterfaceBinding { protocol = InterfaceProtocol::http; endpoint = "/catalog"; }
            @OpenAPIOperation {
                method = Method::get;
                operationId = "browseCatalog";
                requestBinding = SkyViewAaC::HTTP::RequestBinding::query;
                successStatus = SkyViewAaC::HTTP::SuccessStatus::ok;
            }
        }
        port checkoutAPI : OrderProvider {
            @InterfaceBinding { protocol = InterfaceProtocol::http; endpoint = "/orders"; }
            @OpenAPIOperation {
                method = Method::post;
                operationId = "submitOrder";
                requestBinding = SkyViewAaC::HTTP::RequestBinding::json;
                successStatus = SkyViewAaC::HTTP::SuccessStatus::created;
            }
        }
        port statusAPI : StatusProvider {
            @InterfaceBinding { protocol = InterfaceProtocol::http; endpoint = "/order-status"; }
            @OpenAPIOperation {
                method = Method::get;
                operationId = "observeOrder";
                requestBinding = SkyViewAaC::HTTP::RequestBinding::query;
                successStatus = SkyViewAaC::HTTP::SuccessStatus::ok;
            }
        }
        port eventIntake : AcceptanceReceiver {
            @InterfaceBinding { protocol = InterfaceProtocol::http; endpoint = "/internal/order-accepted"; }
            @OpenAPIOperation {
                method = Method::post;
                operationId = "receiveOrderAccepted";
                requestBinding = SkyViewAaC::HTTP::RequestBinding::json;
                successStatus = SkyViewAaC::HTTP::SuccessStatus::noContent;
            }
        }
        port catalogClient : ~CatalogProvider;
        port orderClient : ~OrderProvider;
    }

    part def Catalog {
        doc /* Owns the synthetic catalogue. Gateway callers see entries through its query port. */
        @Implementation {
            'language' = ImplementationLanguage::go;
            module = "catalog";
            sourcePath = "src/catalog";
        }
        port queryAPI : CatalogProvider {
            @InterfaceBinding { protocol = InterfaceProtocol::http; endpoint = "/catalog"; }
            @OpenAPIOperation {
                method = Method::get;
                operationId = "lookupCatalogEntry";
                requestBinding = SkyViewAaC::HTTP::RequestBinding::query;
                successStatus = SkyViewAaC::HTTP::SuccessStatus::ok;
            }
        }
    }

    part def Ordering {
        doc /* Owns accepted receipt data. The local example plans one private, restartable
            receipt store and direct acceptance-event delivery to Gateway. */
        @Implementation {
            'language' = ImplementationLanguage::cSharp;
            module = "ordering";
            sourcePath = "src/ordering";
        }
        port orderAPI : OrderProvider {
            @InterfaceBinding { protocol = InterfaceProtocol::http; endpoint = "/orders"; }
            @OpenAPIOperation {
                method = Method::post;
                operationId = "acceptOrder";
                requestBinding = SkyViewAaC::HTTP::RequestBinding::json;
                successStatus = SkyViewAaC::HTTP::SuccessStatus::created;
            }
        }
        port events : ~AcceptanceReceiver;
        item receipts : OrderReceipt [0..*];
    }

    part def StorefrontSystem {
        ref part customerRole : Customer;
        part gateway : Gateway;
        part catalog : Catalog;
        part orderService : Ordering;

        connection browseFromCustomer connect customerRole.browse to gateway.catalogAPI;
        connection checkoutFromCustomer connect customerRole.checkout to gateway.checkoutAPI;
        connection statusToCustomer connect customerRole.observeOrder to gateway.statusAPI;
        connection catalogLookup connect gateway.catalogClient to catalog.queryAPI;
        connection orderSubmission connect gateway.orderClient to orderService.orderAPI;
        connection acceptedEventDelivery connect orderService.events to gateway.eventIntake;
    }

    part customer : Customer;
    part storefront : StorefrontSystem {
        ref part :>> customerRole = customer;
    }

    part def LocalContainer;
    part def LocalRuntime {
        doc /* One local Linux host. The customer uses the gateway's loopback listener.
            Internal API and event handlers share a private container network. */
        part gatewayContainer : LocalContainer;
        part catalogContainer : LocalContainer;
        part orderingContainer : LocalContainer;
    }

    part localRuntime : LocalRuntime;
    allocation gatewayPlacement allocate storefront.gateway to localRuntime.gatewayContainer {
        @Deployment { runtime = DeploymentRuntime::local; target = "gateway"; }
    }
    allocation catalogPlacement allocate storefront.catalog to localRuntime.catalogContainer {
        @Deployment { runtime = DeploymentRuntime::local; target = "catalog"; }
    }
    allocation orderingPlacement allocate storefront.orderService to localRuntime.orderingContainer {
        @Deployment { runtime = DeploymentRuntime::local; target = "ordering"; }
    }

    use case browseAndSubmit {
        subject shop : StorefrontSystem = storefront;
        actor buyer : Customer = customer;
        objective {
            doc /* The buyer finds a synthetic catalogue entry, submits a quantity and
                sees the matching receipt and accepted event. */
        }
    }

    occurrence nominalCheckout {
        ref part buyer : Customer = customer {
            event occurrence orderSent;
            then event occurrence receiptReceived;
        }
        ref part edge : Gateway = storefront.gateway {
            event occurrence submissionReceived;
            then event occurrence submissionForwarded;
            then event occurrence receiptReceived;
            then event occurrence receiptForwarded;
            then event occurrence eventObserved;
        }
        ref part orders : Ordering = storefront.orderService {
            event occurrence submissionReceived;
            then event occurrence receiptRecorded;
            then event occurrence receiptReturned;
            then event occurrence eventPublished;
        }
        message submit of OrderSubmission from buyer.orderSent to edge.submissionReceived;
        message forward of OrderSubmission from edge.submissionForwarded to orders.submissionReceived;
        message returnReceipt of OrderReceipt from orders.receiptReturned to edge.receiptReceived;
        message showReceipt of OrderReceipt from edge.receiptForwarded to buyer.receiptReceived;
        message reportAcceptance of OrderAccepted from orders.eventPublished to edge.eventObserved;
    }
}

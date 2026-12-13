// SPDX-License-Identifier: MIT

package StructuredHTTP {
    private import SkyViewAaC::Core::*;
    private import SkyViewAaC::HTTP::*;

    item def CatalogQuery {
        attribute sku : ScalarValues::String [1];
        attribute available : ScalarValues::Boolean [0..1];
    }

    item def OrderSubmission {
        attribute sku : ScalarValues::String [1];
        attribute count : ScalarValues::Integer [1];
    }

    item def OrderReceipt {
        attribute confirmed : ScalarValues::Boolean [1];
        attribute receiptId : ScalarValues::String [1];
    }

    port def CatalogAPI {
        in item selection : CatalogQuery [1];
        out item receipt : OrderReceipt [1];
    }

    port def OrderAPI {
        in item submission : OrderSubmission [1];
        out item receipt : OrderReceipt [1];
    }

    port def ReceiptNotice {
        in item notice : OrderReceipt [1];
    }

    part def Catalog {
        @Implementation {
            'language' = ImplementationLanguage::go;
            module = "catalog";
            sourcePath = "src/catalog";
        }
        port browse : CatalogAPI {
            @InterfaceBinding { protocol = InterfaceProtocol::http; endpoint = "/catalog"; }
            @OpenAPIOperation {
                method = Method::get;
                operationId = "browseCatalog";
                requestBinding = RequestBinding::query;
                successStatus = SuccessStatus::ok;
            }
        }
    }

    part def Ordering {
        @Implementation {
            'language' = ImplementationLanguage::python;
            module = "ordering";
            sourcePath = "src/ordering";
        }
        port orders : OrderAPI {
            @InterfaceBinding { protocol = InterfaceProtocol::http; endpoint = "/orders"; }
            @OpenAPIOperation {
                method = Method::post;
                operationId = "submitOrder";
                requestBinding = RequestBinding::json;
                successStatus = SuccessStatus::created;
            }
        }
        port acknowledgments : ReceiptNotice {
            @InterfaceBinding { protocol = InterfaceProtocol::http; endpoint = "/receipts"; }
            @OpenAPIOperation {
                method = Method::post;
                operationId = "acknowledgeReceipt";
                requestBinding = RequestBinding::json;
                successStatus = SuccessStatus::noContent;
            }
        }
    }
}

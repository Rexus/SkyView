// SPDX-License-Identifier: MIT

package ScalarHTTP {
    private import SkyViewAaC::Core::*;
    private import SkyViewAaC::HTTP::*;

    port def ReadyResponse {
        out attribute ready : ScalarValues::Boolean [1];
    }

    port def CountResponse {
        out attribute count : ScalarValues::Integer [1];
    }

    port def LabelResponse {
        out attribute label : ScalarValues::String [1];
    }

    part def Health {
        @Implementation {
            'language' = ImplementationLanguage::go;
            module = "health";
            sourcePath = "src/health";
        }
        port service : ReadyResponse {
            @InterfaceBinding {
                protocol = InterfaceProtocol::http;
                endpoint = "/ready";
            }
            @OpenAPIOperation {
                method = Method::get;
                operationId = "getReady";
            }
        }
    }

    part def Inventory {
        @Implementation {
            'language' = ImplementationLanguage::python;
            module = "inventory";
            sourcePath = "src/inventory";
        }
        port service : CountResponse {
            @InterfaceBinding {
                protocol = InterfaceProtocol::http;
                endpoint = "/count";
            }
            @OpenAPIOperation {
                method = Method::get;
                operationId = "getCount";
            }
        }
    }

    part def Labels {
        @Implementation {
            'language' = ImplementationLanguage::cSharp;
            module = "labels";
            sourcePath = "src/labels";
        }
        port service : LabelResponse {
            @InterfaceBinding {
                protocol = InterfaceProtocol::http;
                endpoint = "/label";
            }
            @OpenAPIOperation {
                method = Method::get;
                operationId = "getLabel";
            }
        }
    }
}

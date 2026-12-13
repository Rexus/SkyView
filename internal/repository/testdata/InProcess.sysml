// SPDX-License-Identifier: MIT

package InProcessScaffolds {
    private import SkyViewAaC::Core::*;

    port def ReadyResult { out attribute ready : ScalarValues::Boolean [1]; }
    port def CountResult { out attribute count : ScalarValues::Integer [1]; }
    port def TextResult { out attribute label : ScalarValues::String [1]; }

    part def Sensor {
        @Implementation {
            'language' = ImplementationLanguage::c;
            module = "sensor";
            sourcePath = "src/sensor";
        }
        port health : ReadyResult {
            @InterfaceBinding {
                protocol = InterfaceProtocol::inProcess;
                endpoint = "read_ready";
            }
        }
    }

    part def Counter {
        @Implementation {
            'language' = ImplementationLanguage::cpp;
            module = "counter";
            sourcePath = "src/counter";
        }
        port totals : CountResult {
            @InterfaceBinding {
                protocol = InterfaceProtocol::inProcess;
                endpoint = "read_total";
            }
        }
    }

    part def Labels {
        @Implementation {
            'language' = ImplementationLanguage::rust;
            module = "labels";
            sourcePath = "src/labels";
        }
        port title : TextResult {
            @InterfaceBinding {
                protocol = InterfaceProtocol::inProcess;
                endpoint = "read_label";
            }
        }
    }
}

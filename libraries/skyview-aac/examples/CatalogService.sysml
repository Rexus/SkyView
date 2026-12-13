// SPDX-License-Identifier: MIT

package CatalogRealization {
    private import SkyViewAaC::Core::*;

    item def CatalogQuery;
    item def CatalogResult;

    port def CatalogAPI {
        in item query : CatalogQuery;
        out item result : CatalogResult;
    }

    part def CatalogService {
        @Implementation {
            'language' = ImplementationLanguage::go;
            module = "catalog";
            sourcePath = "src/catalog";
            buildTarget = "catalog-service";
            owner = "catalog-team";
        }
        @SkyViewAaC::Go::Module {
            importPath = "example.org/store/catalog";
            moduleFile = "src/catalog/go.mod";
        }

        port api : CatalogAPI {
            @InterfaceBinding {
                protocol = InterfaceProtocol::http;
                endpoint = "/catalog";
                contractPath = "contracts/catalog.openapi.yaml";
            }
            @SkyViewAaC::HTTP::OpenAPIOperation {
                method = SkyViewAaC::HTTP::Method::get;
                operationId = "getCatalog";
            }
        }
    }

    part localHost;
    part catalog : CatalogService;
    allocation catalogDeployment allocate catalog to localHost {
        @Deployment {
            runtime = DeploymentRuntime::local;
            target = "catalog-local";
        }
    }

    item generatedContract {
        @Artifact {
            path = "generated/aac/catalog/openapi-types.go";
            ownership = ArtifactOwnership::generated;
            owner = "catalog-team";
        }
    }

    item catalogContract {
        @Artifact {
            path = "contracts/catalog.openapi.yaml";
            ownership = ArtifactOwnership::developer;
        }
    }
}

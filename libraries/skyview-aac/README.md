# SkyViewAaC

SkyViewAaC 1.0.0 is an optional MIT-licensed SysML v2 library for declaring how model elements
map to implementation modules, interface endpoints, deployment targets and repository artifacts.
The model still owns architecture: types, ports, their directions and payloads, connections,
allocations and requirements use ordinary SysML v2. The metadata adds implementation choices to
those definitions and usages.

## Use in a project

1. Obtain the library from a verified SkyView release or signed source revision. Verify its
   model, [LICENSE](LICENSE), and [NOTICE](NOTICE) against [library.json](library.json). Preserve
   these three files together when distributing the library.
2. Place the verified model in your repository's native source closure, for example
   `models/libraries/SkyViewAaC.sysml`. Include only one copy. Keep the project's
   [formal native toolchain](../../docs/standards.md#authority-and-baseline) independent.
3. In `.skyview.methodology.json`, record the dependency ID `skyview-aac`, version `1.0.0`,
   immutable HTTPS source URL and lowercase SHA-256 of `models/SkyViewAaC.sysml` from the manifest.
   The [project Methodology settings](../../docs/projects.md#start-from-an-engineering-template)
   show whether the vendored source matches this pin. The model stays available offline once
   vendored.
4. In a diagram's element menu or in Properties, use **SkyViewAaC library** to open compatible
   definitions. The descriptions show which declarations can participate in generation or
   verification. In Code, type `@` and choose a qualified metadata name from autocomplete, or
   use a private import such as `SkyViewAaC::Core::*` and write the shorter name. Supply explicit
   values and validate the model before generating artifacts.

```sysml
package CatalogSample {
    private import SkyViewAaC::Core::*;

    part def CatalogService {
        @Implementation {
            'language' = ImplementationLanguage::go;
            module = "catalog";
            sourcePath = "src/catalog";
            buildTarget = "catalog-service";
        }
    }
}
```

The version and payload hashes identify this library separately from the SkyView application version
and the [OMG toolchain lock](../../internal/standards/release.json). The library imports only
published SysML/KerML types and has no methodology-library dependency.

## Core mapping

| Metadata | Annotated element | Values and implementation meaning |
| --- | --- | --- |
| `Implementation` | `PartDefinition` or `PartUsage` | `language`, `module`, and `sourcePath` select the implementation language, module identifier and repository-relative source directory. Optional `buildTarget` and `owner` identify a build target and accountable team or role. |
| `InterfaceBinding` | Port or interface definition or usage | `protocol` and `endpoint` select the transport and endpoint identifier. Optional `contractPath` points to a repository-relative contract file. The native interface owns data, direction and relationship semantics. |
| `Deployment` | `AllocationUsage` | `runtime` and `target` identify the runtime and deployment target. The allocation owns the source and destination model identities. |
| `Artifact` | Named item or part definition or usage | `path` identifies a repository-relative file. `ownership` is `generated` or `developer`. Optional `owner` identifies the team or role responsible for the artifact. |

The supported Core enum values are `go`, `c`, `cpp`, `cSharp`, `rust` and `python` for language,
`http`, `inProcess`, `ros2Topic`, `ros2Service` and `ros2Action` for protocol, and `local`
and `ros2` for runtime. An in-process endpoint identifies an explicit callable symbol.
Paths use slash-separated repository names. Build targets and deployment identifiers are data.
Applying metadata never executes a command, downloads a dependency, contacts an endpoint or
writes an implementation file. Ownership declarations alone grant no write permission.

## Technology metadata and examples

The `Go`, `C`, `Cpp`, `CSharp`, `Rust` and `Python` packages describe language-specific build
inputs. `HTTP::OpenAPIOperation` identifies an operation in an explicitly named contract.
`HTTP::RequestBinding` and `HTTP::SuccessStatus` identify the transport encoding and response
status for a typed record operation. `ROS2::Node` records a package, node and optional callback group.
`ROS2::ActionRoles` selects the named goal, result and feedback members on a native port.
Keep `Core` annotations explicit
where the technology metadata refines the implementation. Automation can declare the subset it
supports.

- [Catalog service](examples/CatalogService.sysml) maps a Go service to HTTP/OpenAPI and local deployment.
- [Robot arm controller](examples/RobotArm.sysml) maps a C++ controller to a ROS 2 action and node.
- [Technology choices](examples/TechnologyChoices.sysml) shows C, C#, Rust and Python alternatives.

The examples are model fixtures. Their implementation paths are illustrative identifiers for the
chosen architecture and do not ship a service runtime, ROS workspace or an adapter for each language.

## Verify the library

Run from the SkyView source checkout in the normal Linux development environment:

```sh
go test ./libraries/skyview-aac
SKYVIEW_NATIVE_TESTS=1 go test -count=1 -run TestNativeSkyViewAaC -v ./libraries/skyview-aac
```

The first command checks the declared payload hashes. The native check uses SkyView's separately
installed pinned toolchain and tests importing the library with its examples, refusing the same
consumer without the library, and refusing an unresolved language enumerator. Project validation
and any findings in the official library are reported by SkyView under the existing
[validation policy](../../docs/standards.md#editor-and-api). An incorrect repository path can be
well-typed as a SysML string. Realization tooling must reject paths outside the repository even
after native model validation.

// SPDX-License-Identifier: MIT

library package SkyViewAaC {
    doc /* Optional realization metadata for native SysML v2 models. */

    package Core {
        private import ScalarValues::String;

        enum def ImplementationLanguage {
            go;
            c;
            cpp;
            cSharp;
            rust;
            python;
        }

        enum def InterfaceProtocol {
            http;
            inProcess;
            ros2Topic;
            ros2Service;
            ros2Action;
        }

        enum def DeploymentRuntime {
            local;
            ros2;
        }

        enum def ArtifactOwnership {
            generated;
            developer;
        }

        metadata def Implementation {
            doc /* Maps one named part definition or usage to a module in the repository. */
            attribute 'language' : ImplementationLanguage [1];
            attribute module : String [1];
            attribute sourcePath : String [1];
            attribute buildTarget : String [0..1];
            attribute owner : String [0..1];
        }

        metadata def InterfaceBinding {
            doc /* Maps a port or interface to an implementation endpoint and optional contract file. */
            attribute protocol : InterfaceProtocol [1];
            attribute endpoint : String [1];
            attribute contractPath : String [0..1];
        }

        metadata def Deployment {
            doc /* Records the selected runtime of an allocation and its deployment target identifier. */
            ref :>> annotatedElement : SysML::AllocationUsage [1];
            attribute runtime : DeploymentRuntime [1];
            attribute target : String [1];
        }

        metadata def Artifact {
            doc /* Identifies the repository path and ownership of an artifact modeled as an item or part. */
            attribute path : String [1];
            attribute ownership : ArtifactOwnership [1];
            attribute owner : String [0..1];
        }
    }

    package Go {
        private import ScalarValues::String;

        metadata def Module {
            doc /* Optional Go-specific build context on a software part. */
            attribute importPath : String [1];
            attribute moduleFile : String [0..1];
        }
    }

    package C {
        private import ScalarValues::String;

        metadata def Target {
            doc /* Optional C build target inputs on a software part. */
            attribute publicHeader : String [0..1];
            attribute buildFile : String [0..1];
        }
    }

    package Cpp {
        private import ScalarValues::String;

        metadata def Target {
            doc /* Optional C++ build target inputs on a software part. */
            attribute publicHeader : String [0..1];
            attribute buildFile : String [0..1];
        }
    }

    package CSharp {
        private import ScalarValues::String;

        metadata def Project {
            doc /* Optional .NET project mapping on a software part. */
            attribute projectFile : String [1];
            attribute targetFramework : String [0..1];
        }
    }

    package Rust {
        private import ScalarValues::String;

        metadata def Crate {
            doc /* Optional Cargo crate mapping on a software part. */
            attribute crateName : String [1];
            attribute manifestPath : String [0..1];
        }
    }

    package Python {
        private import ScalarValues::String;

        metadata def Distribution {
            doc /* Optional Python distribution mapping on a software part. */
            attribute distributionName : String [1];
            attribute projectFile : String [0..1];
        }
    }

    package HTTP {
        private import ScalarValues::String;

        enum def Method {
            get;
            head;
            post;
            put;
            patch;
            delete;
            options;
        }

        enum def RequestBinding {
            query;
            json;
        }

        enum def SuccessStatus {
            ok;
            created;
            noContent;
        }

        metadata def OpenAPIOperation {
            doc /* Selects one operation in the contract referred to by Core::InterfaceBinding. */
            attribute method : Method [1];
            attribute operationId : String [1];
            attribute requestBinding : RequestBinding [0..1];
            attribute successStatus : SuccessStatus [0..1];
        }
    }

    package ROS2 {
        private import ScalarValues::String;

        metadata def Node {
            doc /* Identifies a node in a ROS 2 package and its optional callback group. */
            attribute packageName : String [1];
            attribute nodeName : String [1];
            attribute callbackGroup : String [0..1];
        }

        metadata def ActionRoles {
            doc /* Selects the named native goal, result and feedback members of a ROS 2 action port. */
            attribute goalMember : String [1];
            attribute resultMember : String [1];
            attribute feedbackMember : String [1];
        }
    }
}

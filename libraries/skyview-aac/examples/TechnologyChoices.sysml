// SPDX-License-Identifier: MIT

package TechnologyRealizations {
    private import SkyViewAaC::Core::*;

    part def SensorDriver {
        @Implementation {
            'language' = ImplementationLanguage::c;
            module = "sensor_driver";
            sourcePath = "src/sensor_driver";
            buildTarget = "sensor_driver";
        }
        @SkyViewAaC::C::Target {
            publicHeader = "src/sensor_driver/include/sensor.h";
            buildFile = "src/sensor_driver/CMakeLists.txt";
        }
    }

    part def OperatorAPI {
        @Implementation {
            'language' = ImplementationLanguage::cSharp;
            module = "Operator.Api";
            sourcePath = "src/Operator.Api";
        }
        @SkyViewAaC::CSharp::Project {
            projectFile = "src/Operator.Api/Operator.Api.csproj";
            targetFramework = "net10.0";
        }
    }

    part def MotionPlanner {
        @Implementation {
            'language' = ImplementationLanguage::rust;
            module = "motion_planner";
            sourcePath = "src/motion_planner";
        }
        @SkyViewAaC::Rust::Crate {
            crateName = "motion_planner";
            manifestPath = "src/motion_planner/Cargo.toml";
        }
    }

    part def ReplayAnalysis {
        @Implementation {
            'language' = ImplementationLanguage::python;
            module = "replay_analysis";
            sourcePath = "src/replay_analysis";
        }
        @SkyViewAaC::Python::Distribution {
            distributionName = "replay-analysis";
            projectFile = "src/replay_analysis/pyproject.toml";
        }
    }
}

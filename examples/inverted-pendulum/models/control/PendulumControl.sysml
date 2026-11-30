package PendulumControl {
    private import ScalarValues::*;

    package Signals {
        item def State {
            attribute position : ISQ::LengthValue;
            attribute velocity : ISQ::SpeedValue;
            attribute angle : ISQ::AngularMeasureValue;
            attribute angularVelocity : ISQ::AngularVelocityValue;
        }
        item def Measurement {
            attribute position : ISQ::LengthValue;
            attribute angle : ISQ::AngularMeasureValue;
            attribute valid : Boolean;
        }
        item def Estimate {
            attribute position : ISQ::LengthValue;
            attribute velocity : ISQ::SpeedValue;
            attribute angle : ISQ::AngularMeasureValue;
            attribute angularVelocity : ISQ::AngularVelocityValue;
            attribute valid : Boolean;
        }
        item def Force { attribute value : ISQ::ForceValue; }
        port def StateOut { out item value : State; }
        port def StateIn { in item value : State; }
        port def MeasurementOut { out item value : Measurement; }
        port def MeasurementIn { in item value : Measurement; }
        port def EstimateOut { out item value : Estimate; }
        port def EstimateIn { in item value : Estimate; }
        port def ForceOut { out item value : Force; }
        port def ForceIn { in item value : Force; }
    }

    package Blocks {
        part def Controller {
            doc /* Kick breaks the exact downward equilibrium; energy shaping with cart centering
                then captures with LQR. Angle/speed gates and release hysteresis select modes.
                Invalid sensing latches Disabled and commands zero; restart requires a new run.
                Implementation: [Controller.sample](simulation/dynamics.py#L94). */
            port estimate : Signals::EstimateIn;
            port command : Signals::ForceOut;
            calc swingUp : PendulumControlLaws::SwingAcceleration;
            calc swingForce : PendulumDynamics::ForceForAcceleration;
            calc capture : PendulumControlLaws::CaptureReady;
            calc release : PendulumControlLaws::ReleaseRequired;
            calc updateMode : PendulumControlLaws::NextMode;
            calc kickActive : PendulumControlLaws::KickActive;
            calc balance : PendulumControlLaws::BalanceForce;
            attribute sampledBalanceStable : Boolean;
        }
        part def Actuator {
            doc /* Saturation at +/-forceLimit followed by lag 1/(tau*s+1); zero initial force.
                Implementation: [CartPole.rhs](simulation/dynamics.py#L31). */
            port command : Signals::ForceIn;
            port force : Signals::ForceOut;
            calc rate : PendulumDynamics::ActuatorRate;
        }
        part def ForceSum {
            doc /* Add actuator force and the externally applied horizontal disturbance.
                Implementation: [CartPole.rhs](simulation/dynamics.py#L31). */
            port actuator : Signals::ForceIn;
            port disturbance : Signals::ForceIn;
            port total : Signals::ForceOut;
        }
        part def Plant {
            doc /* Coupled nonlinear cart/rod equations and state integration; not two independent plants.
                Includes gravity, uniform-rod inertia, centrifugal coupling, cart and pivot damping.
                Implementation: [CartPole.rhs](simulation/dynamics.py#L31). */
            port force : Signals::ForceIn;
            port motion : Signals::StateOut;
            calc pivotInertia : PendulumDynamics::PivotInertia;
            calc equivalentMass : PendulumDynamics::EffectiveMass;
            calc cartBias : PendulumDynamics::CartBiasForce;
            calc linearAcceleration : PendulumDynamics::CartAcceleration;
            calc angularAcceleration : PendulumDynamics::AngularAcceleration;
            attribute linearizationAgrees : Boolean;
        }
        part def Encoders {
            doc /* Sample and quantize position/angle; validity false at injected sensor fault.
                No angle wrapping in the measurement, no delay beyond the sampling period.
                Implementation: [Controller.sample](simulation/dynamics.py#L94). */
            port motion : Signals::StateIn;
            port measurement : Signals::MeasurementOut;
        }
        part def Estimator {
            doc /* Backward differences of sampled positions with first-order low-pass velocity filters.
                Initial velocities equal the specified initial conditions. Validity propagates.
                Implementation: [Controller.sample](simulation/dynamics.py#L94). */
            port measurement : Signals::MeasurementIn;
            port estimate : Signals::EstimateOut;
        }
        part def Disturbance {
            doc /* Zero in nominal run; rectangular horizontal force pulse in disturbance test.
                Implementation: [simulate](simulation/dynamics.py#L121). */
            port force : Signals::ForceOut;
        }
    }

    part def ControlLoop {
        doc /* Logical feedback from plant through sensing and estimation to the controller.
            [simulate](simulation/dynamics.py#L121) runs the signal loop at the declared sample period. */
        part controller : Blocks::Controller;
        part actuator : Blocks::Actuator;
        part sum : Blocks::ForceSum;
        part plant : Blocks::Plant;
        part encoders : Blocks::Encoders;
        part estimator : Blocks::Estimator;
        part disturbance : Blocks::Disturbance;
        connection command connect controller.command to actuator.command;
        connection driveForce connect actuator.force to sum.actuator;
        connection externalForce connect disturbance.force to sum.disturbance;
        connection totalForce connect sum.total to plant.force;
        connection trueState connect plant.motion to encoders.motion;
        connection measurements connect encoders.measurement to estimator.measurement;
        connection feedback connect estimator.estimate to controller.estimate;
    }

    requirement <'IP-C01'> plantLinearization {
        subject plant : Blocks::Plant;
        doc /* The analytic upright state and input Jacobians shall agree with
            central differences of the nonlinear plant. Compare normalized state
            and input coordinates at the upright equilibrium, using a step of 1e-6
            and relative and absolute tolerances of 1e-6 and 1e-8, respectively. */
        require constraint { plant.linearizationAgrees }
    }

    verification plantNumerics {
        subject plant : Blocks::Plant;
        doc /* Compare the analytic linearization with central differences using
            [numerical_checks](simulation/run.py#L83). This component check supports
            the feedback controller's upright balance design. */
        objective { verify plantLinearization; }
    }

    requirement <'IP-C02'> sampledBalanceStability {
        subject controller : Blocks::Controller;
        doc /* At the upright equilibrium, all closed-loop poles of the sampled five-state
            regulator shall lie inside the unit circle. Include the actuator lag and hold.
            Assume perfect mechanical state estimates and unsaturated actuation at equilibrium. */
        require constraint { controller.sampledBalanceStable }
    }

    verification balanceNumerics {
        subject controller : Blocks::Controller;
        doc /* Compute the maximum pole magnitude of A_d - B_d K at the declared sample period.
            Acceptance checks: [numerical_checks](simulation/run.py#L83). */
        objective { verify sampledBalanceStability; }
    }
}

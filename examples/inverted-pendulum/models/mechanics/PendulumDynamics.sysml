package PendulumDynamics {
    private import ScalarValues::Real;
    private import TrigFunctions::sin;
    private import TrigFunctions::cos;

    doc /* Nonlinear planar cart and uniform rod, with angle zero hanging down and positive
        angle from the downward vertical toward the right. The calculations use SI numerical
        values: kg, m, s, rad, N, N*m and kg*m^2. The signal interfaces carry typed quantities.
        The positive off-diagonal mass term is (rodMass * centerOfMass * cos(angle)). */

    calc def PivotInertia {
        in rodMass : Real;
        in centerOfMass : Real;
        return : Real = 4.0 * rodMass * centerOfMass ^ 2 / 3.0;
    }

    calc def EffectiveMass {
        in totalMass : Real;
        in massMoment : Real;
        in inertia : Real;
        in angle : Real;
        return : Real = totalMass - (massMoment * cos(angle)) ^ 2 / inertia;
    }

    calc def CartBiasForce {
        doc /* Rail drag, centrifugal coupling and the effect of passive pivot torque on the cart. */
        in velocity : Real;
        in angle : Real;
        in angularVelocity : Real;
        in massMoment : Real;
        in inertia : Real;
        in gravity : Real;
        in cartDamping : Real;
        in pivotDamping : Real;
        return : Real = -cartDamping * velocity + massMoment * sin(angle) * angularVelocity ^ 2
            + massMoment * cos(angle) / inertia
            * (pivotDamping * angularVelocity + massMoment * gravity * sin(angle));
    }

    calc def CartAcceleration {
        in totalForce : Real;
        in biasForce : Real;
        in effectiveMass : Real;
        return : Real = (totalForce + biasForce) / effectiveMass;
    }

    calc def AngularAcceleration {
        in linearAcceleration : Real;
        in angle : Real;
        in angularVelocity : Real;
        in massMoment : Real;
        in inertia : Real;
        in gravity : Real;
        in pivotDamping : Real;
        return : Real = -(massMoment * cos(angle) * linearAcceleration
            + massMoment * gravity * sin(angle) + pivotDamping * angularVelocity) / inertia;
    }

    calc def ForceForAcceleration {
        in targetAcceleration : Real;
        in biasForce : Real;
        in effectiveMass : Real;
        return : Real = effectiveMass * targetAcceleration - biasForce;
    }

    calc def ActuatorRate {
        in command : Real;
        in appliedForce : Real;
        in timeConstant : Real;
        return : Real = (command - appliedForce) / timeConstant;
    }
}

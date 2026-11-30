package PendulumControlLaws {
    private import ScalarValues::*;
    private import TrigFunctions::cos;

    doc /* Sampled calculations operate on SI numerical values. Upright error is the
        signed shortest angular distance to pi, wrapped to [-pi, pi). */

    calc def SwingAcceleration {
        doc /* Shape the rod's energy toward its upright value and center the cart.
            The upright potential above hanging rest is 2 * massMoment * gravity. */
        in angle : Real;
        in angularVelocity : Real;
        in position : Real;
        in velocity : Real;
        in inertia : Real;
        in massMoment : Real;
        in gravity : Real;
        in energyGain : Real;
        in centeringGain : Real;
        in velocityGain : Real;
        return : Real = energyGain * (inertia * angularVelocity ^ 2 / 2.0
            - massMoment * gravity * (1.0 + cos(angle))) * angularVelocity * cos(angle)
            - centeringGain * position - velocityGain * velocity;
    }

    calc def CaptureReady {
        in uprightError : Real;
        in angularVelocity : Real;
        in captureAngle : Real;
        in captureSpeed : Real;
        return : Boolean = uprightError ^ 2 < captureAngle ^ 2
            and angularVelocity ^ 2 < captureSpeed ^ 2;
    }

    calc def ReleaseRequired {
        in uprightError : Real;
        in releaseAngle : Real;
        return : Boolean = uprightError ^ 2 > releaseAngle ^ 2;
    }

    calc def NextMode {
        doc /* Sampled transition table. 0 is Swing-up, 1 is Balance, and 2 is Disabled.
            A run starts in Swing-up. Invalid sensing takes priority over capture or release.
            Disabled has no exit until a new run. */
        in previousMode : Integer;
        in measurementValid : Boolean;
        in captureReady : Boolean;
        in releaseReady : Boolean;
        return : Integer = if measurementValid ?
            (if previousMode == 2 ? 2 else
                if previousMode == 1 ? (if releaseReady ? 0 else 1) else
                if captureReady ? 1 else 0)
            else 2;
    }

    calc def KickActive {
        doc /* Break downward rest during the first samples, before energy shaping takes over. */
        in elapsed : Real;
        in kickDuration : Real;
        return : Boolean = elapsed < kickDuration;
    }

    calc def BalanceForce {
        doc /* LQR synthesis uses zero-order-hold discretization of the upright plant including actuator
            lag. SciPy solves the discrete Riccati equation once, using the sample period and declared
            cost weights. Position and its reference are measured from the rail center. The applied
            force estimate uses the last limited command and exact first-order actuator propagation. */
        in position : Real;
        in velocity : Real;
        in uprightError : Real;
        in angularVelocity : Real;
        in estimatedForce : Real;
        in positionGain : Real;
        in velocityGain : Real;
        in angleGain : Real;
        in angularRateGain : Real;
        in appliedForceGain : Real;
        return : Real = -(positionGain * position + velocityGain * velocity + angleGain * uprightError
            + angularRateGain * angularVelocity + appliedForceGain * estimatedForce);
    }
}

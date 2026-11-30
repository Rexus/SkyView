package PendulumParameters {
    private import ScalarValues::*;

    attribute cartMass : ISQ::MassValue = 1[SI::kg];
    attribute rodMass : ISQ::MassValue = 0.2[SI::kg];
    attribute centerOfMass : ISQ::LengthValue = 0.5[SI::m];
    doc /* Uniform rod: total length = 2*centerOfMass; pivot inertia = 4*m*l*l/3.
        The runner derives inertia from this shape assumption, rather than an independent value. */
    attribute gravity : ISQ::AccelerationValue = 9.81[SI::m/SI::s^2];
    attribute cartDamping : Quantities::ScalarQuantityValue = 0.1[SI::N*SI::s/SI::m];
    attribute pivotDamping : Quantities::ScalarQuantityValue = 0.002[SI::N*SI::m*SI::s/SI::rad];
    attribute railHalfTravel : ISQ::LengthValue = 2.5[SI::m];
    attribute forceLimit : ISQ::ForceValue = 15[SI::N];
    attribute actuatorTimeConstant : ISQ::DurationValue = 0.02[SI::s];
    attribute samplePeriod : ISQ::DurationValue = 0.005[SI::s];
    attribute estimatorTimeConstant : ISQ::DurationValue = 0.02[SI::s];
    attribute positionResolution : ISQ::LengthValue = 0.0001[SI::m];
    attribute angleResolution : ISQ::AngularMeasureValue = 0.0001[SI::rad];
    attribute energyGain : Quantities::ScalarQuantityValue = 3[SI::m/(SI::J*SI::s)];
    attribute centeringGain : Quantities::ScalarQuantityValue = 0.5[1/SI::s^2];
    attribute velocityGain : Quantities::ScalarQuantityValue = 1[1/SI::s];
    attribute kickForce : ISQ::ForceValue = 3[SI::N];
    attribute kickDuration : ISQ::DurationValue = 0.25[SI::s];
    attribute captureAngle : ISQ::AngularMeasureValue = 0.55[SI::rad];
    attribute captureSpeed : ISQ::AngularVelocityValue = 2[SI::rad/SI::s];
    attribute releaseAngle : ISQ::AngularMeasureValue = 0.65[SI::rad];
    doc /* Discrete LQR cost weights apply per sample to numerical states normalized by
        1 m, 1 m/s, 1 rad, 1 rad/s and 1 N applied force. The held command is normalized by 1 N. */
    attribute positionWeight : Real = 10;
    attribute velocityWeight : Real = 1;
    attribute angleWeight : Real = 80;
    attribute angularVelocityWeight : Real = 1;
    attribute appliedForceWeight : Real = 0.01;
    attribute forceWeight : Real = 0.2;
    attribute horizon : ISQ::DurationValue = 25[SI::s];
    attribute initialPosition : ISQ::LengthValue = 0[SI::m];
    attribute initialAngle : ISQ::AngularMeasureValue = 0[SI::rad];
    attribute initialVelocity : ISQ::SpeedValue = 0[SI::m/SI::s];
    attribute initialAngularVelocity : ISQ::AngularVelocityValue = 0[SI::rad/SI::s];
    attribute disturbanceStart : ISQ::DurationValue = 15[SI::s];
    attribute disturbanceDuration : ISQ::DurationValue = 0.2[SI::s];
    attribute disturbanceForce : ISQ::ForceValue = 1[SI::N];
    attribute sensorFaultTime : ISQ::DurationValue = 18[SI::s];
    attribute acquisitionDeadline : ISQ::DurationValue = 12[SI::s];
    attribute recoveryDeadline : ISQ::DurationValue = 20[SI::s];
    attribute angleTolerance : ISQ::AngularMeasureValue = 0.05[SI::rad];
    attribute positionTolerance : ISQ::LengthValue = 0.1[SI::m];
    attribute relativeTolerance : Real = 0.0000001;
    attribute absoluteTolerance : Real = 0.000000001;
}

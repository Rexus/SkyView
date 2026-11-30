package PendulumRequirements {
    use case swingUpAndBalance {
        subject system : InvertedPendulum::Experiment = InvertedPendulum::experiment;
        objective {
            doc /* From downward rest, raise the pendulum and hold it upright near rail center;
                recover from the specified horizontal force pulse without crossing the rail limits. */
        }
    }
    action operatingCycle {
        doc /* Nominal operating sequence from initialization through upright balance.
            PendulumControlLaws::NextMode defines per-sample transitions including release and disable. */
        first start;
        then action initialize;
        then action kick;
        then action shapeEnergy;
        then action capture;
        then action balance;
        then done;
    }
    requirement <'IP-01'> acquireAndHold {
        subject system : InvertedPendulum::Experiment;
        doc /* IP-01: With nominal parameters and valid sensing, the experiment shall keep
            absolute upright angle error <= angleTolerance and absolute cart position <=
            positionTolerance at every control sample from acquisitionDeadline through horizon.
            Start at declared initial state. */
        require constraint { system.acquiredAndHeld }
    }
    requirement <'IP-02'> recoverFromPush {
        subject system : InvertedPendulum::Experiment;
        doc /* IP-02: Apply disturbanceForce at disturbanceStart for disturbanceDuration.
            The experiment shall meet both balance tolerances at every control sample
            from recoveryDeadline through horizon. */
        require constraint { system.recoveredAndHeld }
    }
    requirement <'IP-03'> respectLimits {
        subject system : InvertedPendulum::Experiment;
        doc /* IP-03: In nominal and push tests, absolute position shall stay strictly below
            railHalfTravel and absolute limited command and actual actuator force shall not exceed forceLimit.
            Crossing the travel boundary aborts simulation; no impact or hardware stopping is claimed. */
        require constraint { system.withinTravelAndForce }
    }
    requirement <'IP-04'> sensorLossDisables {
        subject system : InvertedPendulum::Experiment;
        doc /* IP-04: On invalid sensing at sensorFaultTime, command shall be zero at the next
            sample and remain zero. Actual force decays with actuator lag; balance is not required
            after sensor loss. A new run is required to re-enable control. */
        require constraint { system.disabledOnSensorFault }
    }
}

package PendulumVerification {
    analysis swingUpResponse {
        subject system : InvertedPendulum::Experiment = InvertedPendulum::experiment;
        objective {
            doc /* External SciPy analysis: compare nominal, push and sensor-loss trajectories.
                Results are JSON/CSV/SVG under the chosen output directory, bound to the source hash.
                Method: sampled control, zero-order hold and RK45 integration, no stochastic inputs. */
        }
    }
    verification nominal {
        doc /* Start at downward rest with valid sensing and measure acquisition, travel and force limits.
            Acceptance checks: [assess](simulation/run.py#L57). */
        subject system : InvertedPendulum::Experiment = InvertedPendulum::experiment;
        objective { verify PendulumRequirements::acquireAndHold; verify PendulumRequirements::respectLimits; }
    }
    verification disturbance {
        doc /* Inject the declared force pulse and measure recovery, travel and force limits.
            Acceptance checks: [assess](simulation/run.py#L57). */
        subject system : InvertedPendulum::Experiment = InvertedPendulum::experiment;
        objective { verify PendulumRequirements::recoverFromPush; verify PendulumRequirements::respectLimits; }
    }
    verification sensorLoss {
        doc /* Inject invalid sensing and check zero command and the latched Disabled mode.
            Acceptance checks: [assess](simulation/run.py#L57). */
        subject system : InvertedPendulum::Experiment = InvertedPendulum::experiment;
        objective { verify PendulumRequirements::sensorLossDisables; }
    }
}

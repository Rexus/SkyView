package InvertedPendulum {
    doc /* Educational cart-on-a-rail swing-up and automatic balance experiment.
        Angle is zero hanging down, pi radians upright; positive x is right.
        Rigid planar uniform rod with viscous rail/pivot loss. Computational
        signals do not represent mechanical power transfer or hardware tests. */
    private import ScalarValues::*;

    part def Experiment {
        doc /* Mechanical assembly and sampled controller integrated as one simulation. */
        part mechanics : PendulumMechanics::Assembly;
        part control : PendulumControl::ControlLoop;
        doc /* Observed results are supplied by the external runner, not preset passing values. */
        attribute acquiredAndHeld : Boolean;
        attribute recoveredAndHeld : Boolean;
        attribute withinTravelAndForce : Boolean;
        attribute disabledOnSensorFault : Boolean;
    }
    part experiment : Experiment {
        doc /* System overall: a simulated cart, pendulum and controller. Follow the
            mechanics or control subsystem to inspect its realization. Three scenarios
            exercise nominal acquisition, push recovery and sensor loss.
            The [simulation runner](simulation/run.py) integrates the experiment. */
    }
    dependency numericalPlantRepresentsAssembly from PendulumControl::ControlLoop::plant to Experiment::mechanics;
}

# Inverted pendulum example

A cart moves along a horizontal rail to swing a hinged rod from downward rest into upright balance.
Open [InvertedPendulum.sysml](../examples/inverted-pendulum/models/InvertedPendulum.sysml) in SkyView to explore the mechanics,
control loop, requirements, operating sequence and planned verification cases.

[![Native-model-derived control loop](images/pendulum-control.svg)](images/pendulum-control.svg)

This schematic uses the native model's seven blocks, typed port payloads and seven connections.
Arrows show computational signal direction, verified from the output/input payloads. They are not
mechanical power bonds. This is a generated preview, not a SkyView screenshot or standard graphical notation.

**Contents:** [Explore](#explore-in-skyview) · [Run](#run-the-simulation) ·
[Control](#control-and-physical-assumptions) · [Checks](#checks-and-results) ·
[Change the model](#change-parameters-or-topology) · [References](#references)

## Explore in SkyView

1. Start SkyView using the [local run guide](local-development.md). Select the **Examples** workspace
   and choose **Inverted pendulum** in the Projects panel.
2. **System overall** opens automatically. Double-click **mechanics**
   or **control** to open its owning model and scope. The control file also has a **Control loop**
   saved view of the seven signal connections.
3. Select a part and open **Properties**. **Documentation** or **Type documentation** links to the
   owning function in `simulation/`. The same code is browsable directly in the project tree.
4. Open `models/PendulumRequirements.sysml` in **Requirements** to review IP-01–IP-04. Open each
   requirement's details to follow its planned verification cases to `PendulumVerification.sysml`.
5. Open **Project actions → Validate project** to check the saved model with the official pilot.
   To make changes, choose **Duplicate project** in the same menu and select an editable workspace.

The example follows the systems engineering V. Start with the use case and system acceptance
criteria, refine the design into mechanics and control, and follow the implementation links. Check
the plant component's linearization before reviewing the integrated nominal, disturbance, and
sensor-loss scenarios. [NASA Systems Engineering Handbook, product realization][7]

| Level | Owning file and evidence |
| --- | --- |
| System design | [InvertedPendulum.sysml](../examples/inverted-pendulum/models/InvertedPendulum.sysml) assembles the mechanical and control subsystems. |
| System intent | [PendulumRequirements.sysml](../examples/inverted-pendulum/models/PendulumRequirements.sysml) owns the use case, operating sequence, and four system requirements. |
| Subsystems and components | [PendulumMechanics.sysml](../examples/inverted-pendulum/models/mechanics/PendulumMechanics.sysml) defines the mechanical assembly. [PendulumControl.sysml](../examples/inverted-pendulum/models/control/PendulumControl.sysml) owns the feedback loop, interfaces and component checks IP-C01 and IP-C02. |
| Equations and controller behavior | [PendulumDynamics.sysml](../examples/inverted-pendulum/models/mechanics/PendulumDynamics.sysml) defines the nonlinear plant and force response. [PendulumControlLaws.sysml](../examples/inverted-pendulum/models/control/PendulumControlLaws.sysml) defines the swing-up law, capture/release gates, mode transitions and balance command. |
| Shared inputs | [PendulumParameters.sysml](../examples/inverted-pendulum/models/PendulumParameters.sysml) owns the scalar and SI quantity inputs. |
| Implementation | [dynamics.py](../examples/inverted-pendulum/simulation/dynamics.py) runs the plant and controller. [run.py](../examples/inverted-pendulum/simulation/run.py) integrates the cases and records measurements. |
| System verification | [PendulumVerification.sysml](../examples/inverted-pendulum/models/PendulumVerification.sysml) declares three cases with five native `verify` links. [The result file](pendulum-results.json) records the simulation verdicts and component check. |

To evaluate one equation, open the file menu for `PendulumDynamics.sysml` and choose
**Evaluate calculation**. Select `PendulumDynamics::PivotInertia` and enter `0.2, 0.5` in input order.
The official pilot evaluates the calculation and returns about `0.06667` in kg·m². The Python
runner handles time integration, estimation, LQR gain synthesis and verification. It consumes a
projection of the resolved SysML expressions.

## Run the simulation

Use Python **3.12 or later**. On Windows, the commands below run in the existing AlmaLinux WSL terminal,
from the SkyView repository root. They also work in a Linux shell:

```sh
python3 -m venv ~/.cache/skyview/pendulum-venv
~/.cache/skyview/pendulum-venv/bin/python -m pip install -r examples/inverted-pendulum/simulation/requirements.txt
~/.cache/skyview/pendulum-venv/bin/python examples/inverted-pendulum/simulation/run.py
```

On a machine where a suitable Python environment is already active, the last two commands become
`python -m pip install -r examples/inverted-pendulum/simulation/requirements.txt` and `python examples/inverted-pendulum/simulation/run.py`.
No MATLAB or Simulink installation is required. NumPy, SciPy and Matplotlib are optional scientific
analysis dependencies, separate from SkyView's Go runtime; see [third-party notices](../THIRD_PARTY_NOTICES.md#optional-pendulum-analysis-tools).

Run the Python example from a terminal. The project tree in SkyView lets you inspect its code
alongside the model, and the official pilot handles in-app SysML validation and calculation evaluation.

The runner writes `bin/pendulum-results/` (ignored by Git):

- `report.json`: verdicts, observed requirement values, parameters, model/implementation fingerprints,
  library versions, LQR gain and numerical checks.
- `nominal.csv`, `disturbance.csv`, `sensorLoss.csv`: time histories with SI units in the header.
- `response.svg` / `.png`: actual simulation response, including the expected loss of balance after shutdown.
- `control-loop.svg` / `.png`: selected native signal topology.

A failed requirement, invalid binding, stale input or numerical check returns a nonzero exit status.
The newest attempt replaces the report status immediately, so an interrupted run cannot masquerade
as an older pass. Older plot files can remain after a failure; always inspect the current report first.
Use `--output another-directory` to retain a separate experiment's complete results.

## Control and physical assumptions

The example follows the cart-pole energy-shaping and local-balance approach described in MIT's
Underactuated Robotics notes [1]. The implementation is original and extends the ideal point-mass
case to a uniform rigid rod, with pivot inertia derived from mass and center-of-mass distance.
The native calculations specify the nonlinear equations. Python evaluates those expressions and
checks the analytic upright linearization in [dynamics.py](../examples/inverted-pendulum/simulation/dynamics.py)
against finite differences.

A short force kick breaks the exact downward equilibrium. Energy shaping with cart-centering feedback
raises the rod. An angle/speed gate hands over to discrete LQR at the declared sample period.
A wider release gate provides hysteresis. The actuator limits the requested force and adds a first-order
lag. Two quantized position measurements feed filtered finite-difference velocity estimates.
The modeled transition calculation latches the controller off when sensing becomes invalid.
The controller restarts only with a new run. Applied force decays over the actuator time constant.

The current model uses a 1 kg cart, 0.2 kg rod, 0.5 m pivot-to-center distance, ±2.5 m cart travel and ±15 N
actuator force. These are chosen educational values, not specifications for an existing rig. The rod is
1 m long. Angle is **0 rad downward and π rad upright**. The plot wraps upright error to ±180° and leaves
gaps at wrap crossings; a gap is not a solver reset. Positive cart travel and external force point right.

The numerical state contains cart position/velocity, rod angle/angular velocity, and actuator force.
SciPy RK45 integrates the coupled nonlinear equations between controller samples, with zero-order-held
commands [2]. Default sample period and maximum integration step are 5 ms, relative tolerance is `1e-7`,
and absolute tolerance is `1e-9` on the SI numerical state. The run lasts 25 s. Parameters and event times
must satisfy the runner's explicit ordering and sample-grid checks. No random inputs or seed are used.
SciPy discretizes the five-state upright linearization with a zero-order hold and solves the discrete
algebraic Riccati equation [3]. The fifth state is applied force. The controller estimates it from
the previous limited command and the exact first-order lag model. Cost weights apply per sample to
SI-normalized states and to the held command.

The fidelity boundary includes gravity, inertia, nonlinear coupling, viscous rail/pivot losses, force saturation,
actuator lag, sampling, quantization, velocity estimation and a horizontal force disturbance. It excludes
motor voltage/current/thermal behavior, backlash, flexibility, Coulomb friction, encoder wrap, stochastic noise,
transport delays, hard-stop impacts and real hardware. A rail-boundary event aborts the simulation;
it is not a hardware safety controller or proof of global stability.

## Checks and results

[![Swing-up, push recovery and sensor-loss response](images/pendulum-response.svg)](images/pendulum-response.svg)

The native requirements define acceptance criteria. The separate report records observations from the
simulation. Acceptance is evaluated on the declared 5 ms control grid, and rail crossing
uses an integration event. The runner checks the following native verification targets:

| Native case | Requirement | Experiment and acceptance |
| --- | --- | --- |
| `PendulumControl::plantNumerics` | `PendulumControl::plantLinearization` | Compare the analytic upright Jacobians with central differences of the nonlinear plant |
| `PendulumControl::balanceNumerics` | `PendulumControl::sampledBalanceStability` | Check that all five closed-loop poles lie inside the unit circle at the sample period |
| `PendulumVerification::nominal` | `PendulumRequirements::acquireAndHold` | Start at declared downward rest; hold within 0.05 rad upright error and 0.1 m center error from 12 s through 25 s |
| `PendulumVerification::nominal`, `PendulumVerification::disturbance` | `PendulumRequirements::respectLimits` | Complete without reaching ±2.5 m rail travel; limited command and actual actuator force stay within ±15 N |
| `PendulumVerification::disturbance` | `PendulumRequirements::recoverFromPush` | Apply 1 N from 15.0 to 15.2 s; meet both balance tolerances from 20 s through 25 s |
| `PendulumVerification::sensorLoss` | `PendulumRequirements::sensorLossDisables` | Invalidate sensing at 18 s; command zero by the next sample and remain disabled; subsequent loss of balance is expected |

These numbers summarize the shipped model. Edit the model rather than this table to change an experiment,
and refresh the summary after review. Numerical checks also verify the original coupled mass equations,
the capture and release thresholds, all three modes and the disable latch, and energy conservation
in an unforced and undamped reference case.
Repeating nominal acquisition with the maximum solver step halved must retain acceptance and
stay within 0.005 m position difference and 0.005 rad angle difference over the trajectory.

Checked locally on 2026-11-30 with AlmaLinux WSL, Python 3.12.11 and the pinned scientific dependencies.
All three scenarios and eight numerical checks passed. Balance capture occurred at 1.69 s, maximum
absolute cart travel was 1.774 m, and maximum applied force was 14.997 N. The local sampled pole radius
was 0.993268. The source-bound
[recorded report](pendulum-results.json) contains the complete numerical evidence and fingerprints.

The complete project passed the published **2026-04** baseline with pilot kernel **0.59.0**
and Java 21. The report lists 96 findings from the official standard libraries separately from
project diagnostics. The projection tests cover 13 connections and seven verification references
across the model files. [Validation policy](standards.md)

The browser check followed the system diagram to the control subsystem, opened the controller's
Python implementation, and navigated from IP-01 to its verification case. The project tests
exercise ZIP export, copy independence, and the read-only template boundary.

## Change parameters or topology

The native files under `examples/inverted-pendulum/models/` own the model. The generated
`simulation/model.json` holds a projection of the official pilot's resolved parameters, dimensions,
scalar expressions, signal connections and verification bindings. Its fingerprint covers each model file's relative path
and LF-normalized bytes, so changing or moving any model file requires regeneration.

After a source edit, use Java 21 and the official kernel/libraries as described in the
[drone validation setup](drone-example.md#regenerate-the-sequence-preview). In PowerShell at the repo root:

```powershell
& $env:SYSML_JAVA -cp $env:SYSML_KERNEL scripts/ExportSysML.java $env:SYSML_LIBRARY examples/inverted-pendulum/models 'InvertedPendulum,PendulumControl,PendulumControlLaws,PendulumDynamics,PendulumMechanics,PendulumParameters,PendulumRequirements,PendulumVerification' bin/pendulum-native.json
if ($LASTEXITCODE -ne 0) { throw 'Native SysML validation failed' }
python examples/inverted-pendulum/simulation/model.py bin/pendulum-native.json
if ($LASTEXITCODE -ne 0) { throw 'Model projection failed' }
```

Then rerun the simulation in the Python environment above. The adapter reads native expression objects,
checks unit dimensions and verifies output/input payload types. The Python runner executes only the
declared scalar operations in the projection. It rejects stale exports using the
validator's `.source.sha256` sidecar. The runner rejects unhandled topology or verification changes instead
of simulating the old wiring. It is an explicit adapter for this example, not a general SysML execution engine.
Changes to requirements, assumptions or algorithms need semantic review as well as regeneration.

After a passing run, refresh the two guide SVGs from `bin/pendulum-results/control-loop.svg` and
`response.svg`, and refresh `docs/pendulum-results.json` from `report.json`. Preserve failed results in a
separate output directory before another run if they are needed for comparison. Useful experiments include
reducing force authority, changing rod mass/length, slowing the sample rate or increasing the push.
Failure is a valid experimental outcome; keep the acceptance criteria independent of controller tuning.

## References

1. Russ Tedrake, MIT, [Underactuated Robotics: cart-pole dynamics and swing-up](https://underactuated.mit.edu/acrobot.html).
2. SciPy, [solve_ivp and RK45 integration](https://docs.scipy.org/doc/scipy/reference/generated/scipy.integrate.solve_ivp.html).
3. SciPy, [zero-order hold](https://docs.scipy.org/doc/scipy/reference/generated/scipy.signal.cont2discrete.html)
   and [discrete algebraic Riccati equation](https://docs.scipy.org/doc/scipy/reference/generated/scipy.linalg.solve_discrete_are.html).
4. MathWorks, [Create a simple Simulink model](https://www.mathworks.com/help/simulink/gs/create-a-simple-model.html): block/signal presentation context; no MathWorks code or models are included.
5. OMG, [SysML 2.0](https://www.omg.org/spec/SysML/2.0): language authority.
6. Systems Modeling, [official pilot 2026-04](https://github.com/Systems-Modeling/SysML-v2-Pilot-Implementation/releases/tag/2026-04): native validator and standard libraries.

7. NASA, [Systems Engineering Handbook, product realization][7].
8. MathWorks File Exchange, [Inverted Pendulum: Swing up & LQR Control design](https://www.mathworks.com/matlabcentral/fileexchange/97182-inverted-pendulum-swing-up-lqr-control-design-matlab-code), an independent MATLAB example for comparison.

[7]: https://science.nasa.gov/wp-content/uploads/2023/04/nasa_systems_engineering_handbook_0.pdf

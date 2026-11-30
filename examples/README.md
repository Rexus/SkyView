# SkyView example projects

Choose **Examples** in the SkyView workspace selector to browse the projects shipped with the
release. Choose **Project actions → Duplicate project** to copy one into an editable workspace.

| Example | Model and supporting material |
| --- | --- |
| [Starter system](starter/) | Small introduction to parts and connections |
| [Inspection drone](inspection-drone/) | Subsystems, requirements, mission behavior and a sequence preview |
| [Inverted pendulum](inverted-pendulum/) | Cart-and-rail model, swing-up controller and numerical simulation |

Each directory keeps its `skyview.project.json` manifest and native sources under `models/`.
Builds embed the project files, including the pendulum simulation. Analysis tools run separately
from SkyView.

# SPDX-License-Identifier: MIT

from setuptools import setup


PACKAGE = "tabletop_arm_console"

setup(
    name=PACKAGE,
    version="0.1.0",
    packages=[PACKAGE],
    data_files=[
        ("share/ament_index/resource_index/packages", ["resource/" + PACKAGE]),
        ("share/" + PACKAGE, ["package.xml"]),
        ("share/" + PACKAGE + "/launch", ["launch/simulation.launch.py"]),
    ],
    install_requires=["setuptools"],
    maintainer="SkyView maintainers",
    maintainer_email="rexus@users.noreply.github.com",
    description="Operator console and integration check for the SkyView virtual arm.",
    license="MIT",
    entry_points={
        "console_scripts": [
            "operator_console = tabletop_arm_console.operator:main",
            "verify_virtual_bench = tabletop_arm_console.acceptance:main",
        ],
    },
)

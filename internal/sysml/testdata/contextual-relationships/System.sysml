package ContextUse {
    private import ContextTypes::*;

    part <'A'> hostA : Host;
    part <'B'> hostB : Host;
    item <'TPL'> template : Template;
    dependency <'COPY'> cloneDisk from hostA::disk to template::disk;
    dependency <'INSTALL'> installSoftware from hostA::system::agent to template::image::software;

    part <'ROOT'> lab {
        part <'SHELL'> shell {
            part <'LEAF'> leaf { port endpoint : Link; }
        }
        part <'RECEIVER'> device { port endpoint : Link; }
        connection <'WIRE'> networkLink connect shell.leaf.endpoint to device.endpoint;
    }
}

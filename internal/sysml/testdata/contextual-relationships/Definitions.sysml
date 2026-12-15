package ContextTypes {
    port def Link;
    part def Computing { part processor; }
    part def Networked { part adapter; }
    part def Host specializes Computing, Networked {
        part system {
            port outbound : Link;
            part agent;
        }
        part disk { port inbound : Link; }
        connection wire connect system.outbound to disk.inbound;
    }
    item def Image { item software; }
    item def Template {
        item image : Image;
        part disk;
    }
}

package Equipment {
    port def Telemetry;

    part def Service {
        port telemetry : Telemetry;
    }

    part def Host {
        part service : Service;
    }
}

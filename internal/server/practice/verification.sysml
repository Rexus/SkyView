package System {
    item def FanCommand;
    port def ControlCommandPort {
        inout item command : FanCommand;
    }
    part def RoomVentilation {
        part fan {
            port commandIn : ControlCommandPort;
        }
        part controller {
            port commandOut : ControlCommandPort;
        }
        connection fanCommand connect controller.commandOut to fan.commandIn;
    }
    part roomVentilation : RoomVentilation;
    part def Occupant;

    requirement def MinimumAirflow {
        doc /* The ventilation system shall supply at least 30 litres of fresh air per second while occupied. */
    }
    requirement def MaximumSoundLevel {
        doc /* The ventilation system shall stay at or below 35 dBA measured one metre away during normal operation. */
    }

    requirement airflowTarget : MinimumAirflow;
    satisfy airflowTarget by roomVentilation;

    use case requestFreshAir {
        subject installation : RoomVentilation = roomVentilation;
        actor occupant : Occupant;
    }
}

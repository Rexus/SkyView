package System {
    part def RoomVentilation {
        part fan;
    }
    part roomVentilation : RoomVentilation;
    part def Occupant;

    requirement def MinimumAirflow {
        doc /* The ventilation system shall supply at least 30 litres of fresh air per second while occupied. */
    }
    requirement def MaximumSoundLevel {
        doc /* The ventilation system shall stay at or below 35 dBA measured one metre away during normal operation. */
    }

    use case requestFreshAir {
        subject installation : RoomVentilation = roomVentilation;
        actor occupant : Occupant;
    }
}

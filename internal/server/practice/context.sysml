package System {
    doc /* A room ventilation system supplies fresh air to an occupied room. */

    part def RoomVentilation {
        doc /* The ventilation equipment includes a fan. The room and its occupants
               are outside that equipment boundary. */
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
}

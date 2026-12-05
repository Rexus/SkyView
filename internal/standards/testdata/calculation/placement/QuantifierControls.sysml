package QuantifierControls {
    private import ScalarValues::*;
    private import ControlFunctions::*;

    calc def Empty {
        return : Boolean = (1..0)->forAll { in x : Integer; x != x };
    }
}

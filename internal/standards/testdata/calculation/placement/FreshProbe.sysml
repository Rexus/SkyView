package FreshProbe {
    calc def Selected {
        return : ScalarValues::Boolean = PlacementProbe::Evaluate(3, 3, (1, 1, 3), 3, 2, (1, 1, 1));
    }
    calc def Controls {
        return : ScalarValues::Boolean =
            QuantifierControls::Empty() and
            PlacementProbe::Evaluate(3, 3, (1, 2, 3), 3, 2, (1, 1, 1)) and
            PlacementProbe::Evaluate(3, 3, (3, 1, 2), 3, 2, (1, 1, 1)) and
            not PlacementProbe::Evaluate(3, 3, (1, 2, 4), 3, 2, (1, 1, 1)) and
            not PlacementProbe::Evaluate(3, 3, (1, 2), 3, 2, (1, 1, 1)) and
            not PlacementProbe::Evaluate(3, 3, (1, 2, 3), 3, 2, (2, 1, 0)) and
            not PlacementProbe::Evaluate(3, 3, (1, 2, 3), 2, 2, (1, 1, 0));
    }
}

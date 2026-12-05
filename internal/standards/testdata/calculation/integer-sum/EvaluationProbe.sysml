package EvaluationProbe {
    calc def Sum {
        return : ScalarValues::Integer = IntegerFunctions::sum((1, 1, 1));
    }
    calc def Guard {
        return : ScalarValues::Boolean = IntegerFunctions::sum((1, 1, 1)) == 3;
    }
    calc def DistinctSum {
        return : ScalarValues::Integer = IntegerFunctions::sum((1, 2, 3));
    }
    calc def NestedGuard {
        return : ScalarValues::Boolean = not (DistinctSum() == 6);
    }
    calc def SupportedComparisons {
        return : ScalarValues::Boolean =
            NumericalFunctions::sum((1, 1, 1)) == 3 and
            NumericalFunctions::sum((1, 2, 3)) == 6 and
            not (NumericalFunctions::sum((1, 2, 3)) == 3);
    }
}

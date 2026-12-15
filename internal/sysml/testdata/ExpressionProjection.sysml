package ExpressionProjection {
    part def Device;

    part def Assembly {
        part members : Device[0..*];
        ref part candidate : Device[0..1];
        ref part empty : Device[0..1] = null;
        ref part 'null' : Device[0..1] = ();
        ref part selected : Device[0..1] = if candidate === null ? null else candidate;
        attribute active : ScalarValues::Boolean =
            if candidate === null ? false else (candidate !== empty and candidate !== ());
        attribute same : ScalarValues::Boolean = 'null' === null;
        attribute levels : ScalarValues::Integer[0..*] = (if active ? 1 else 2, (3, 4,), 5,);
    }

    part sample : Assembly {
        part :>> members = ('unit-a', 'unit-b');
        part 'unit-a' : Device subsets members;
        part 'unit-b' : Device subsets members;
    }
}

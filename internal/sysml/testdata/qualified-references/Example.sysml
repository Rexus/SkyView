package Example {
    part left : Definitions::Derived;
    part right : Definitions::Derived;

    dependency inheritedUse from left::leaf to right::leaf;
}

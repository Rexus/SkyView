package SequentialActions {
    action def ExplicitOrder {
        action archive;
        action inspect;

        succession begin first start then inspect;
        succession continueWork first inspect then archive;
        succession finish first archive then done;
    }

    action def InlineOrder {
        first start;
        then action inspect;
        then action archive;
        then done;
    }

    action def Unordered {
        action inspect;
        action archive;
    }
}

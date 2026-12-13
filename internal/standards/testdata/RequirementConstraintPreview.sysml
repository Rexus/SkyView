package RequirementConstraintPreview {
    part def TestRig;

    requirement def SafeOperation {
        doc /* **Design rationale:** Keep verification records separate. */
        subject rig : TestRig;

        require constraint operatingProcedure {
            /* An ordinary comment is not the constraint text. */
            language "English" /*
                The rig shall stop before the access door is opened.

                Record every inspection and keep the following order:
                * Confirm the controller is idle.
                  * Record the status indicator.
                * Close the access door before restarting.

                Treat <img src=inspection-marker> as literal text.
                An identifier longer than the detail column can still wrap:
                OversizedSyntheticConstraintIdentifier_123456789012345678901234567890123456789012345678901234567890123456789012345678901234567890
            */
        }

        assume constraint staffing {
            rep <'REP-1'> operatingNote language "en" /* An operator is present. */
        }

        require constraint formalCheck { true and not false }
        require constraint noBody {}
    }

    requirement safeOperation : SafeOperation;
}

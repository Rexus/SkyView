package PendulumMechanics {
    part def Rail {
        doc /* Horizontal guide; exceeding PendulumParameters::railHalfTravel stops the experiment. */
    }
    part def Cart {
        attribute mass : ISQ::MassValue = PendulumParameters::cartMass;
    }
    part def Rod {
        attribute mass : ISQ::MassValue = PendulumParameters::rodMass;
        attribute centerOfMass : ISQ::LengthValue = PendulumParameters::centerOfMass;
    }
    part def Pivot {
        doc /* One revolute degree of freedom, with viscous loss; mounted on the cart.
                Implementation: [CartPole.rhs](simulation/dynamics.py#L31). */
    }
    part def Drive {
        doc /* Horizontal force actuator represented by force saturation and first-order lag.
                Implementation: [CartPole.rhs](simulation/dynamics.py#L31). */
    }
    part def Encoder {
        doc /* Position or angle encoder; quantization and sampling modeled, no random noise. */
    }
    part def Assembly {
        part rail : Rail;
        part cart : Cart;
        part rod : Rod;
        part pivot : Pivot;
        part drive : Drive;
        part cartEncoder : Encoder;
        part pivotEncoder : Encoder;
        connection cartGuide connect cart to rail;
        connection cartPivot connect cart to pivot;
        connection pivotRod connect pivot to rod;
        connection driveCart connect drive to cart;
        connection positionMeasurement connect cart to cartEncoder;
        connection angleMeasurement connect pivot to pivotEncoder;
    }
}

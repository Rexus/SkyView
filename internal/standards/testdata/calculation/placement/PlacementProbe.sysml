package PlacementProbe {
    private import ScalarValues::*;
    private import ControlFunctions::*;
    constraint def DistinctPlacement {
        in hostCount : Integer;
        in storageHostCount : Integer;
        in storageHostIndices : Integer[0..*] ordered nonunique;
        in poolReplicaCount : Integer;
        in minimumReplicasForIO : Integer;
        in replicaCopiesByHost : Integer[0..*] ordered nonunique;
        hostCount >= 1 and storageHostCount >= 1 and storageHostCount <= hostCount and
        poolReplicaCount >= 1 and poolReplicaCount <= storageHostCount and
        minimumReplicasForIO >= 2 and poolReplicaCount - 1 >= minimumReplicasForIO and
        SequenceFunctions::size(storageHostIndices) == storageHostCount and
        storageHostIndices->forAll { in hostIndex : Integer; hostIndex >= 1 and hostIndex <= hostCount } and
        (1..SequenceFunctions::size(storageHostIndices))->forAll {
            in i : Integer;
            (1..SequenceFunctions::size(storageHostIndices))->forAll {
                in j : Integer;
                i == j or storageHostIndices#(i) != storageHostIndices#(j)
            }
        } and
        SequenceFunctions::size(replicaCopiesByHost) == storageHostCount and
        NumericalFunctions::sum(replicaCopiesByHost) == poolReplicaCount and
        replicaCopiesByHost->forAll { in copies : Integer; copies >= 0 and copies <= 1 }
    }
    calc def Evaluate {
        in hostCount : Integer;
        in storageHostCount : Integer;
        in storageHostIndices : Integer[0..*] ordered nonunique;
        in poolReplicaCount : Integer;
        in minimumReplicasForIO : Integer;
        in replicaCopiesByHost : Integer[0..*] ordered nonunique;
        return valid : Boolean = DistinctPlacement(hostCount, storageHostCount, storageHostIndices, poolReplicaCount, minimumReplicasForIO, replicaCopiesByHost);
    }
}

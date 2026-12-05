package Placement {
    private import Equipment::Host;
    private import Inventory::rack;

    part clusterA : Host;
    part clusterB : Host;
    allocation primary allocate clusterA.service to rack;
    allocation secondary allocate clusterB.service to rack;
    allocation redundant allocate clusterA.service to rack;
}

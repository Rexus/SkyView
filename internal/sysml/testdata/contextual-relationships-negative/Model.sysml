package InvalidContext {
    part def Left { part duplicate; }
    part def Right { part duplicate; }
    part def Host specializes Left, Right;
    part host : Host;
    part receiver;
    dependency ambiguous from host::duplicate to receiver;
}

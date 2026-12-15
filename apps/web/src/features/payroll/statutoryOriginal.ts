// A deduction visible on the wage is not permission to fetch its source.
// Old projections with no explicit source flag also stay closed.
export function readableBasis(basis: import('@chnhcm/api-client').Models['StatutoryBasis']) {
  if (!basis || !('canReadOriginal' in basis) || basis.canReadOriginal !== true ||
    !basis.assignmentId?.trim() || !basis.revision?.trim()) return;
  return {
    assignment: basis.assignmentId,
    revision: basis.revision,
    region: basis.region,
    evidence: basis.evidence,
  };
}

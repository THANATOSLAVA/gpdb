//---------------------------------------------------------------------------
//	Greenplum Database
//	Copyright (C) 2009 Greenplum, Inc.
//
//	@filename:
//		CPhysicalInnerNLJoin.cpp
//
//	@doc:
//		Implementation of inner nested-loops join operator
//---------------------------------------------------------------------------

#include "gpopt/operators/CPhysicalInnerNLJoin.h"

#include "gpos/base.h"
#include "gpos/common/CAutoRef.h"

#include "gpopt/base/CCastUtils.h"
#include "gpopt/base/CDistributionSpecHashed.h"
#include "gpopt/base/CDistributionSpecNonSingleton.h"
#include "gpopt/base/CDistributionSpecReplicated.h"
#include "gpopt/base/CUtils.h"
#include "gpopt/operators/CExpressionHandle.h"
#include "gpopt/operators/CPredicateUtils.h"


using namespace gpopt;


//---------------------------------------------------------------------------
//	@function:
//		CPhysicalInnerNLJoin::CPhysicalInnerNLJoin
//
//	@doc:
//		Ctor
//
//---------------------------------------------------------------------------
CPhysicalInnerNLJoin::CPhysicalInnerNLJoin(CMemoryPool *mp)
	: CPhysicalNLJoin(mp)
{
	// Inner NLJ creates two distribution requests for children:
	// (0) Outer child is requested for ANY distribution, and inner child is requested for a Replicated (or a matching) distribution
	// (1) Outer child is requested for Replicated distribution, and inner child is requested for Non-Singleton

	SetDistrRequests(2);
}


//---------------------------------------------------------------------------
//	@function:
//		CPhysicalInnerNLJoin::~CPhysicalInnerNLJoin
//
//	@doc:
//		Dtor
//
//---------------------------------------------------------------------------
CPhysicalInnerNLJoin::~CPhysicalInnerNLJoin()
{
}



//---------------------------------------------------------------------------
//	@function:
//		CPhysicalInnerNLJoin::PdsRequired
//
//	@doc:
//		Compute required distribution of the n-th child;
//		this function creates two distribution requests:
//
//		(0) Outer child is requested for ANY distribution, and inner child is
//		  requested for a Replicated (or a matching/Hashed) distribution,
//		  this request is created by calling CPhysicalJoin::PdsRequired()
//
//		(1) Outer child is requested for Replicated distribution, and inner child
//		  is requested for Non-Singleton (or Singleton if outer delivered Universal distribution)
//
//---------------------------------------------------------------------------
CDistributionSpec *
CPhysicalInnerNLJoin::PdsRequired(CMemoryPool * /*mp*/,
								  CExpressionHandle & /*exprhdl*/,
								  CDistributionSpec *,	//pdsRequired,
								  ULONG /*child_index*/,
								  CDrvdPropArray * /*pdrgpdpCtxt*/,
								  ULONG	 // ulOptReq
) const
{
	GPOS_RAISE(
		CException::ExmaInvalid, CException::ExmiInvalid,
		GPOS_WSZ_LIT(
			"PdsRequired should not be called for CPhysicalInnerNLJoin"));
	return NULL;
}

CEnfdDistribution *
CPhysicalInnerNLJoin::Ped(CMemoryPool *mp, CExpressionHandle &exprhdl,
						  CReqdPropPlan *prppInput, ULONG child_index,
						  CDrvdPropArray *pdrgpdpCtxt, ULONG ulOptReq)
{
	GPOS_ASSERT(2 > child_index);
	GPOS_ASSERT(ulOptReq < UlDistrRequests());

	CEnfdDistribution::EDistributionMatching dmatch =
		Edm(prppInput, child_index, pdrgpdpCtxt, ulOptReq);
	CDistributionSpec *const pdsRequired = prppInput->Ped()->PdsRequired();

	// if expression has to execute on a single host then we need a gather
	if (exprhdl.NeedsSingletonExecution())
	{
		return GPOS_NEW(mp) CEnfdDistribution(
			PdsRequireSingleton(mp, exprhdl, pdsRequired, child_index), dmatch);
	}

	if (exprhdl.HasOuterRefs())
	{
		if (CDistributionSpec::EdtSingleton == pdsRequired->Edt() ||
			CDistributionSpec::EdtStrictReplicated == pdsRequired->Edt())
		{
			return GPOS_NEW(mp) CEnfdDistribution(
				PdsPassThru(mp, exprhdl, pdsRequired, child_index), dmatch);
		}
		return GPOS_NEW(mp) CEnfdDistribution(
			GPOS_NEW(mp)
				CDistributionSpecReplicated(CDistributionSpec::EdtReplicated),
			CEnfdDistribution::EdmSatisfy);
	}

	if (GPOS_FTRACE(EopttraceDisableReplicateInnerNLJOuterChild) ||
		0 == ulOptReq)
	{
		if (1 == child_index)
		{
			CEnfdDistribution *pEnfdHashedDistribution =
				CPhysicalJoin::PedInnerHashedFromOuterHashed(
					mp, exprhdl, dmatch, (*pdrgpdpCtxt)[0]);
			if (pEnfdHashedDistribution)
				return pEnfdHashedDistribution;

			CDistributionSpec *pdsOuter =
				CDrvdPropPlan::Pdpplan((*pdrgpdpCtxt)[0])->Pds();

			// If outer child is replicated, request the inner child to be
			// hashed. This is an optimization for the case where inner
			// child is also StrictReplicated.
			if (!GPOS_FTRACE(EopttraceForceSingleSegReplicatedJoin) &&
				CDistributionSpec::EdtStrictReplicated == pdsOuter->Edt())
			{
				CColRefSet *innerCols = exprhdl.DeriveOutputColumns(1);
				CColRefSet *predCols = exprhdl.DeriveUsedColumns(2);

				// derive columns from the inner child that are also used in the
				// join predicate
				CColRefSet *predInnerCols = GPOS_NEW(mp) CColRefSet(mp);
				predInnerCols->Include(innerCols);
				predInnerCols->Intersection(predCols);

				CExpressionArray *pdrgpexprHashed =
					GPOS_NEW(mp) CExpressionArray(mp);

				// Find a hashable column from inner child to request Hashed
				// distribution;
				// first, try to use a column from inner child
				// that appears in the join predicate, mainly to align the data
				// distribution with the upper operators (like subsequent joins)
				// requesting distribution on the same key.
				if (0 < predInnerCols->Size())
				{
					CColRef *hashable_key =
						CUtils::ExtractRedistributableKey(mp, predInnerCols);
					if (NULL != hashable_key)
					{
						pdrgpexprHashed->Append(
							CUtils::PexprScalarIdent(mp, hashable_key));
					}
				}
				predInnerCols->Release();

				// 2. Fallback: If no join predicate key is hashable, try ANY
				// hashable column from the inner child.
				// Regardless of what column we pick (e.g. highly skewed to a
				// single segment), joining the result of a hash filter across
				// all segments will always be at least as good as doing the
				// entire join on a single segment.
				if (0 == pdrgpexprHashed->Size())
				{
					if (0 < innerCols->Size())
					{
						CColRef *hashable_key =
							CUtils::ExtractRedistributableKey(mp, innerCols);
						if (NULL != hashable_key)
						{
							pdrgpexprHashed->Append(
								CUtils::PexprScalarIdent(mp, hashable_key));
						}
					}
				}

				if (pdrgpexprHashed->Size() > 0)
				{
					// Create hashed distribution spec for inner child
					CDistributionSpecHashed *pdshashedEquiv =
						GPOS_NEW(mp) CDistributionSpecHashed(
							pdrgpexprHashed, true /*fNullsColocated*/);
					pdshashedEquiv->ComputeEquivHashExprs(mp, exprhdl);
					return GPOS_NEW(mp) CEnfdDistribution(
						pdshashedEquiv, CEnfdDistribution::EdmExact);
				}

				pdrgpexprHashed->Release();
			}
		}
		return CPhysicalJoin::Ped(mp, exprhdl, prppInput, child_index,
								  pdrgpdpCtxt, ulOptReq);
	}
	GPOS_ASSERT(1 == ulOptReq);

	if (0 == child_index)
	{
		return GPOS_NEW(mp) CEnfdDistribution(
			GPOS_NEW(mp)
				CDistributionSpecReplicated(CDistributionSpec::EdtReplicated),
			dmatch);
	}

	// compute a matching distribution based on derived distribution of outer child
	CDistributionSpec *pdsOuter =
		CDrvdPropPlan::Pdpplan((*pdrgpdpCtxt)[0])->Pds();
	if (CDistributionSpec::EdtUniversal == pdsOuter->Edt())
	{
		// first child is universal, request second child to execute on a single host to avoid duplicates
		return GPOS_NEW(mp) CEnfdDistribution(
			GPOS_NEW(mp) CDistributionSpecSingleton(), dmatch);
	}

	return GPOS_NEW(mp)
		CEnfdDistribution(GPOS_NEW(mp) CDistributionSpecNonSingleton(), dmatch);
}

// EOF

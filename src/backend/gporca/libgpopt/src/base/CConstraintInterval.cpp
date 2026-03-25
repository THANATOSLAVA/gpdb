//---------------------------------------------------------------------------
//	Greenplum Database
//	Copyright (C) 2012 EMC Corp.
//
//	@filename:
//		CConstraintInterval.cpp
//
//	@doc:
//		Implementation of interval constraints
//---------------------------------------------------------------------------

#include "gpopt/base/CConstraintInterval.h"

#include "gpos/base.h"
#include "gpos/common/CAutoRef.h"

#include "gpopt/base/CCastUtils.h"
#include "gpopt/base/CColRefSetIter.h"
#include "gpopt/base/CConstraintConjunction.h"
#include "gpopt/base/CConstraintDisjunction.h"
#include "gpopt/base/CConstraintNegation.h"
#include "gpopt/base/CDatumSortedSet.h"
#include "gpopt/base/CDefaultComparator.h"
#include "gpopt/base/COptCtxt.h"
#include "gpopt/base/CUtils.h"
#include "gpopt/operators/CPredicateUtils.h"
#include "gpopt/operators/CScalarArray.h"
#include "gpopt/operators/CScalarIdent.h"
#include "gpopt/operators/CScalarIsDistinctFrom.h"
#include "naucrates/md/IMDScalarOp.h"

using namespace gpopt;

//---------------------------------------------------------------------------
//	@function:
//		CConstraintInterval::CConstraintInterval
//
//	@doc:
//		Ctor
//
//---------------------------------------------------------------------------
CConstraintInterval::CConstraintInterval(CMemoryPool *mp, const CColRef *colref,
										 CRangeArray *pdrgprng,
										 BOOL fIncludesNull)
	: CConstraint(mp),
	  m_pcr(colref),
	  m_pdrgprng(pdrgprng),
	  m_fIncludesNull(fIncludesNull)
{
	GPOS_ASSERT(NULL != colref);
	GPOS_ASSERT(NULL != pdrgprng);
	m_pcrsUsed = GPOS_NEW(mp) CColRefSet(mp);
	m_pcrsUsed->Include(colref);
}

//---------------------------------------------------------------------------
//	@function:
//		CConstraintInterval::~CConstraintInterval
//
//	@doc:
//		Dtor
//
//---------------------------------------------------------------------------
CConstraintInterval::~CConstraintInterval()
{
	m_pdrgprng->Release();
	m_pcrsUsed->Release();
}

//---------------------------------------------------------------------------
//	@function:
//		CConstraintInterval::FContradiction
//
//	@doc:
//		Check if this constraint is a contradiction. An interval is a contradiction if
//		it has no ranges and the null flag is not set
//
//---------------------------------------------------------------------------
BOOL
CConstraintInterval::FContradiction() const
{
	return (!m_fIncludesNull && 0 == m_pdrgprng->Size());
}

//---------------------------------------------------------------------------
//	@function:
//		CConstraintInterval::IsConstraintUnbounded
//
//	@doc:
//		Check if this interval is unbounded. An interval is unbounded if
//		it has a (-inf, inf) range and the null flag is set
//
//---------------------------------------------------------------------------
BOOL
CConstraintInterval::IsConstraintUnbounded() const
{
	return IsConstraintUnbounded(true /*fNullIncluded*/);
}

// When fNullIncluded is true, only unbounded if null is also
// included.  When false, only checks the range bounds regardless
// of null status.
BOOL
CConstraintInterval::IsConstraintUnbounded(BOOL fNullIncluded) const
{
	if (fNullIncluded && !m_fIncludesNull)
	{
		return false;
	}
	return (1 == m_pdrgprng->Size() &&
			(*m_pdrgprng)[0]->IsConstraintUnbounded());
}

//---------------------------------------------------------------------------
//	@function:
//		CConstraintInterval::PcnstrCopyWithRemappedColumns
//
//	@doc:
//		Return a copy of the constraint with remapped columns
//
//---------------------------------------------------------------------------
CConstraint *
CConstraintInterval::PcnstrCopyWithRemappedColumns(
	CMemoryPool *mp, UlongToColRefMap *colref_mapping, BOOL must_exist)
{
	CColRef *colref = CUtils::PcrRemap(m_pcr, colref_mapping, must_exist);
	return PcnstrRemapForColumn(mp, colref);
}

//---------------------------------------------------------------------------
//	@function:
//		CConstraintInterval::GetConstraintOnSegmentId
//
//	@doc:
//		Returns the constraint for system column gp_segment_id
//
//---------------------------------------------------------------------------

CConstraint *
CConstraintInterval::GetConstraintOnSegmentId() const
{
	if (FConstraintOnSegmentId())
	{
		return (CConstraint *) this;
	}

	return NULL;
}

//---------------------------------------------------------------------------
//	@function:
//		CConstraintInterval::PciIntervalFromScalarConst
//
//	@doc:
//		Create an interval constraint from a scalar constant (TRUE or FALSE)
//		on a known column.  TRUE maps to unbounded (all values match),
//		FALSE maps to empty (no values match).
//
//---------------------------------------------------------------------------
CConstraintInterval *
CConstraintInterval::PciIntervalFromScalarConst(CMemoryPool *mp,
												CColRef *colref,
												CExpression *pexpr)
{
	GPOS_ASSERT(NULL != colref);
	GPOS_ASSERT(NULL != pexpr);
	GPOS_ASSERT(CUtils::FScalarConst(pexpr));

	// Only an explicit TRUE produces an unbounded (all-inclusive)
	// interval. Anything else — FALSE or NULL — is treated as an
	// empty interval (contradiction), since non-TRUE predicates
	// exclude all rows in WHERE-clause semantics.
	if (CUtils::FScalarConstTrue(pexpr))
	{
		return PciUnbounded(mp, colref, true /*fIncludesNull*/);
	}

	return GPOS_NEW(mp) CConstraintInterval(
		mp, colref, GPOS_NEW(mp) CRangeArray(mp), false /*fIncludesNull*/);
}

//---------------------------------------------------------------------------
//	@function:
//		CConstraintInterval::PcnstrFromSingleBaseColExpr
//
//	@doc:
//		Create a constraint from a scalar expression that references exactly
//		one base column.  The colref is derived directly from the
//		expression.  The result is a CConstraint (typically an interval,
//		but may be a conjunction or disjunction when children produce
//		constraints on different colrefs, e.g. base vs phantom).
//
//		The infer_nulls_as flag controls how a NULL predicate result is
//		treated:
//		- false (WHERE semantics): only TRUE qualifies; NULL is excluded.
//		- true  (CHECK semantics): TRUE or NULL qualifies; only FALSE
//		  is excluded.
//
//		Let r(expr) denote the set of column values for which expr
//		evaluates to TRUE, and r'(expr) the set for which expr evaluates
//		to TRUE or NULL.  In other words, r uses infer_nulls_as = false
//		(NULL is treated as FALSE), while r' uses infer_nulls_as = true
//		(NULL is treated as TRUE).  The flag passed to children of
//		boolean operators follows these rules:
//
//		Expression			Equivalent				Intuition
//		------------------	---------------------	---------------------------------------------
//		r(x AND y)			r(x) intersect r(y)		same: both x and y must be true to qualify
//		r(x OR  y)			r(x) union r(y)			same: at least one of x or y must be true
//		r(NOT x)			complement(r'(x))		flipped: x must be false (not true, not null)
//		r'(x AND y)			r'(x) intersect r'(y)	same: both x and y must not be false
//		r'(x OR  y)			r'(x) union r'(y)		same: at least one of x or y must not be false
//		r'(NOT x)			complement(r(x))		flipped: x must not be true (false or null)
//
//		appendOr controls whether OR ranges are merged:
//		- true:  ranges are appended as-is (no sorting/merging).
//		- false: ranges are sorted and adjacent/overlapping ranges merged.
//
//---------------------------------------------------------------------------
CConstraint *
CConstraintInterval::PcnstrFromSingleBaseColExpr(CMemoryPool *mp,
												 CExpression *pexpr,
												 BOOL infer_nulls_as,
												 BOOL appendOr)
{
	GPOS_ASSERT(NULL != pexpr);
	GPOS_ASSERT(pexpr->Pop()->FScalar());
	GPOS_ASSERT(1 == pexpr->DeriveUsedColumns()->Size());

	switch (pexpr->Pop()->Eopid())
	{
		case COperator::EopScalarNullTest:
		{
			return PciIntervalFromScalarNullTest(mp, pexpr);
		}
		case COperator::EopScalarBoolOp:
			return PcnstrFromSingleBaseColBoolOp(mp, pexpr, infer_nulls_as,
												 appendOr);
		case COperator::EopScalarCmp:
			return PciIntervalFromScalarCmp(mp, pexpr, infer_nulls_as);
		case COperator::EopScalarIsDistinctFrom:
			return PciIntervalFromScalarIDF(mp, pexpr);
		case COperator::EopScalarArrayCmp:
			if (GPOS_FTRACE(EopttraceArrayConstraints))
			{
				return PcnstrIntervalFromScalarArrayCmp(mp, pexpr,
														infer_nulls_as);
			}
			return NULL;

		default:
			return NULL;
	}
}

//---------------------------------------------------------------------------
//	@function:
//		CConstraintInterval::PcnstrIntervalFromScalarArrayCmp
//
//	@doc:
//		Create a single sorted, deduplicated CConstraintInterval from a
//		scalar array comparison (IN / NOT IN).  Returns NULL if no
//		interval can be built.  Only handles EcmptEq and EcmptNEq;
//		other comparison types fall through to the default case and
//		return NULL.
//
//---------------------------------------------------------------------------
CConstraintInterval *
CConstraintInterval::PcnstrIntervalFromScalarArrayCmp(CMemoryPool *mp,
													  CExpression *pexpr,
													  BOOL infer_nulls_as)
{
	GPOS_ASSERT(NULL != pexpr);
	GPOS_ASSERT(CUtils::FScalarArrayCmp(pexpr));

	// Obtain the underlying array, stripping ScalarArrayCoerceExpr if
	// present, then verify all elements are const.
	CExpression *pexprArray = CUtils::PexprScalarArrayChild(pexpr);

	if (!CUtils::FScalarConstArray(pexprArray) ||
		0 == CUtils::UlScalarArrayArity(pexprArray))
	{
		return NULL;
	}

	// --- Process the column side ---
	const CColRef *pcr =
		GetColrefForConstraint((*pexpr)[0], pexpr, IMDIndex::EmdindBtree);
	if (NULL == pcr)
	{
		return NULL;
	}

	// OpFamily check on the const side.
	// Even though we can physically reach the datum under a cast, the
	// comparison semantics between the constant's original type and the
	// operator's opfamily may be incompatible: the operator compares
	// values in its opfamily's ordering, and the unwrapped constant's
	// type may define a different ordering.  Unlike the column side,
	// where an opfamily mismatch lets us fall back to a phantom column,
	// there is no such fallback for constants — so we bail out.
	CScalarConst *popScConst = CUtils::PScalarArrayConstChildAt(pexprArray, 0);

	if (GPOS_FTRACE(EopttraceConsiderOpfamiliesForDistribution) &&
		!CPredicateUtils::FOpInOpfamily(popScConst, pexpr,
										IMDIndex::EmdindBtree))
	{
		return NULL;
	}

	CScalarArrayCmp *popScArrayCmp = CScalarArrayCmp::PopConvert(pexpr->Pop());
	IMDType::ECmpType cmp_type = CUtils::ParseCmpType(popScArrayCmp->MdIdOp());

	const IComparator *pcomp = COptCtxt::PoctxtFromTLS()->Pcomp();
	gpos::CAutoRef<CDatumSortedSet> apdatumsortedset(
		GPOS_NEW(mp) CDatumSortedSet(mp, pexprArray, pcomp));
	// construct ranges representing IN or NOT IN
	CRangeArray *prgrng = GPOS_NEW(mp) CRangeArray(mp);

	switch (cmp_type)
	{
		case IMDType::EcmptEq:
		{
			// IN case, create ranges [X, X] [Y, Y] [Z, Z]
			for (ULONG ul = 0; ul < apdatumsortedset->Size(); ul++)
			{
				(*apdatumsortedset)[ul]->AddRef();
				CRange *prng = GPOS_NEW(mp)
					CRange(pcomp, IMDType::EcmptEq, (*apdatumsortedset)[ul]);
				prgrng->Append(prng);
			}
			break;
		}
		case IMDType::EcmptNEq:
		{
			// NOT IN case, create ranges: (-inf, X) (X, Y) (Y, Z) (Z, inf)
			IDatum *pprevdatum = NULL;
			IDatum *datum = NULL;

			for (ULONG ul = 0; ul < apdatumsortedset->Size(); ul++)
			{
				if (0 != ul)
				{
					pprevdatum->AddRef();
				}

				datum = (*apdatumsortedset)[ul];
				datum->AddRef();

				IMDId *mdid = datum->MDId();
				mdid->AddRef();

				CRange *prng = GPOS_NEW(mp)
					CRange(mdid, pcomp, pprevdatum, CRange::EriExcluded, datum,
						   CRange::EriExcluded);
				prgrng->Append(prng);

				pprevdatum = datum;
			}

			// add the last datum, making range (last, inf)
			IMDId *mdid = pprevdatum->MDId();
			pprevdatum->AddRef();
			mdid->AddRef();
			CRange *prng = GPOS_NEW(mp)
				CRange(mdid, pcomp, pprevdatum, CRange::EriExcluded, NULL,
					   CRange::EriExcluded);
			prgrng->Append(prng);
			break;
		}
		default:
		{
			// does not handle IS DISTINCT FROM
			prgrng->Release();
			return NULL;
		}
	}

	return GPOS_NEW(mp) CConstraintInterval(mp, pcr, prgrng, infer_nulls_as);
}

//---------------------------------------------------------------------------
//	@function:
//		CConstraintInterval::PciIntervalFromConstraint
//
//	@doc:
//		Create interval from any general constraint that references only one column
//
//---------------------------------------------------------------------------
CConstraintInterval *
CConstraintInterval::PciIntervalFromConstraint(CMemoryPool *mp,
											   CConstraint *pcnstr,
											   CColRef *colref)
{
	if (NULL == pcnstr)
	{
		GPOS_ASSERT(
			NULL != colref &&
			"Must provide valid column reference to construct unbounded interval");
		return PciUnbounded(mp, colref, true /*fIncludesNull*/);
	}

	if (EctInterval == pcnstr->Ect())
	{
		pcnstr->AddRef();
		return dynamic_cast<CConstraintInterval *>(pcnstr);
	}

	CColRefSet *pcrsUsed = pcnstr->PcrsUsed();
	GPOS_ASSERT(1 == pcrsUsed->Size());

	CColRef *pcrFirst = pcrsUsed->PcrFirst();
	GPOS_ASSERT_IMP(NULL != colref, pcrFirst == colref);

	CExpression *pexprScalar = pcnstr->PexprScalar(mp);

	// Const carries no colref; map directly to unbounded/empty
	if (CUtils::FScalarConst(pexprScalar))
	{
		return PciIntervalFromScalarConst(mp, pcrFirst, pexprScalar);
	}

	// The input references a single colref, so the round-trip
	// through PexprScalar lets the Bool handler,
	// PcnstrFromSingleBaseColBoolOp, merge conjunctive or
	// disjunctive intervals into one interval.
	CConstraint *pcnstrResult = PcnstrFromSingleBaseColExpr(mp, pexprScalar);
	if (NULL == pcnstrResult)
	{
		// Fall back to unbounded since the caller doesn't expect NULL.
		return PciUnbounded(mp, pcrFirst, true /*fIncludesNull*/);
	}

	GPOS_ASSERT(EctInterval == pcnstrResult->Ect());
	return dynamic_cast<CConstraintInterval *>(pcnstrResult);
}

//---------------------------------------------------------------------------
//	@function:
//		CConstraintInterval::PciIntervalFromScalarNullTest
//
//	@doc:
//		Create interval from scalar null test.
//
//---------------------------------------------------------------------------
CConstraintInterval *
CConstraintInterval::PciIntervalFromScalarNullTest(CMemoryPool *mp,
												   CExpression *pexpr)
{
	GPOS_ASSERT(NULL != pexpr);
	GPOS_ASSERT(CUtils::FScalarNullTest(pexpr));

	CExpression *pexprChild = (*pexpr)[0];
	const CColRef *colref =
		GetColrefForConstraint(pexprChild, pexpr, IMDIndex::EmdindBtree);
	if (NULL == colref)
	{
		return NULL;
	}

	return GPOS_NEW(mp) CConstraintInterval(
		mp, colref, GPOS_NEW(mp) CRangeArray(mp), true /*fIncludesNull*/);
}


//---------------------------------------------------------------------------
//	@function:
//		CConstraintInterval::PciIntervalFromScalarCmp
//
//	@doc:
//		Helper for create interval from comparison between a column and
//		a constant
//
//---------------------------------------------------------------------------
CConstraintInterval *
CConstraintInterval::PciIntervalFromColConstCmp(CMemoryPool *mp,
												CColRef *colref,
												IMDType::ECmpType cmp_type,
												CScalarConst *popScConst,
												BOOL infer_nulls_as)
{
	CConstraintInterval *pcri = NULL;
	CRangeArray *pdrngprng = PciRangeFromColConstCmp(mp, cmp_type, popScConst);

	if (NULL != pdrngprng)
	{
		// (col = const) usually implies (col IS NOT NULL) for these ops since
		// NULLs are inferred as false.  But, if asked to infer NULLS as true (e.g
		// in table constraints), include NULL in the final interval.
		pcri = GPOS_NEW(mp)
			CConstraintInterval(mp, colref, pdrngprng, infer_nulls_as);
	}
	return pcri;
}


//---------------------------------------------------------------------------
//	@function:
//		CConstraintInterval::PciIntervalFromScalarCmp
//
//	@doc:
//		Create interval from scalar comparison expression.
//		Supports casted constants on the right side.
//
//---------------------------------------------------------------------------
CConstraintInterval *
CConstraintInterval::PciIntervalFromScalarCmp(CMemoryPool *mp,
											  CExpression *pexpr,
											  BOOL infer_nulls_as)
{
	GPOS_ASSERT(NULL != pexpr);
	GPOS_ASSERT(CUtils::FScalarCmp(pexpr));
	CExpression *pexprConst = (*pexpr)[1];

	// Without an accessible datum (const or binary-coercible cast of const)
	// we cannot build a range, so bail out early.
	if (!CUtils::FScalarConst(pexprConst) &&
		!CCastUtils::FBinaryCoercibleCastedConst(pexprConst))
	{
		return NULL;
	}

	// --- Process the column side ---
	const CColRef *pcr =
		GetColrefForConstraint((*pexpr)[0], pexpr, IMDIndex::EmdindBtree);
	if (NULL == pcr)
	{
		return NULL;
	}

	// --- Process the const side ---
	CScalarConst *popScConst;
	if (CUtils::FScalarConst(pexprConst))
	{
		popScConst = CScalarConst::PopConvert(pexprConst->Pop());
	}
	else
	{
		GPOS_ASSERT(CCastUtils::FBinaryCoercibleCastedConst(pexprConst));
		popScConst = CScalarConst::PopConvert((*pexprConst)[0]->Pop());
	}

	// OpFamily check on the const side.
	// Even though we can access the physical datum under a cast, the
	// comparison semantics between the constant's original type and the
	// operator's opfamily may be incompatible: the operator compares
	// values in its opfamily's ordering, and the unwrapped constant's
	// type may define a different ordering.  Unlike the column side,
	// where an opfamily mismatch lets us fall back to a phantom column,
	// there is no such fallback for constants — so we bail out.
	if (GPOS_FTRACE(EopttraceConsiderOpfamiliesForDistribution) &&
		!CPredicateUtils::FOpInOpfamily(popScConst, pexpr,
										IMDIndex::EmdindBtree))
	{
		return NULL;
	}

	CScalarCmp *popScCmp = CScalarCmp::PopConvert(pexpr->Pop());
	return PciIntervalFromColConstCmp(mp, const_cast<CColRef *>(pcr),
									  popScCmp->ParseCmpType(), popScConst,
									  infer_nulls_as);
}


//---------------------------------------------------------------------------
//	@function:
//		CConstraintInterval::PciIntervalFromScalarIDF
//
//	@doc:
//		Create interval from "col IS DISTINCT FROM const" expression.
//		Mirrors PciIntervalFromScalarCmp and supports casted constants
//		on the right side.  The underlying operator is the equality op,
//		which IDF inherits from CScalarCmp.
//
//		Special case: when the constant is NULL, "col IS DISTINCT FROM
//		NULL" is equivalent to "col IS NOT NULL", handled via complement.
//
//---------------------------------------------------------------------------
CConstraintInterval *
CConstraintInterval::PciIntervalFromScalarIDF(CMemoryPool *mp,
											  CExpression *pexpr)
{
	GPOS_ASSERT(NULL != pexpr);
	GPOS_ASSERT(CPredicateUtils::FIDF(pexpr));

	CExpression *pexprConst = (*pexpr)[1];

	// Without an accessible datum (const or binary-coercible cast of const)
	// we cannot build a range, so bail out early.
	if (!CUtils::FScalarConst(pexprConst) &&
		!CCastUtils::FBinaryCoercibleCastedConst(pexprConst))
	{
		return NULL;
	}

	// --- Process the column side ---
	const CColRef *pcr =
		GetColrefForConstraint((*pexpr)[0], pexpr, IMDIndex::EmdindBtree);
	if (NULL == pcr)
	{
		return NULL;
	}

	// --- Process the const side ---
	CScalarConst *popScConst;
	if (CUtils::FScalarConst(pexprConst))
	{
		popScConst = CScalarConst::PopConvert(pexprConst->Pop());
	}
	else
	{
		GPOS_ASSERT(CCastUtils::FBinaryCoercibleCastedConst(pexprConst));
		popScConst = CScalarConst::PopConvert((*pexprConst)[0]->Pop());
	}

	// OpFamily check on the const side.
	// Even though we can physically reach the datum under a cast, the
	// comparison semantics between the constant's original type and the
	// operator's opfamily may be incompatible: the operator compares
	// values in its opfamily's ordering, and the unwrapped constant's
	// type may define a different ordering.  Unlike the column side,
	// where an opfamily mismatch lets us fall back to a phantom column,
	// there is no such fallback for constants — so we bail out.
	if (GPOS_FTRACE(EopttraceConsiderOpfamiliesForDistribution) &&
		!CPredicateUtils::FOpInOpfamily(popScConst, pexpr,
										IMDIndex::EmdindBtree))
	{
		return NULL;
	}

	IDatum *datum = popScConst->GetDatum();

	// col IS DISTINCT FROM NULL  =>  col IS NOT NULL
	if (datum->IsNull())
	{
		CConstraintInterval *pcriChild = GPOS_NEW(mp) CConstraintInterval(
			mp, pcr, GPOS_NEW(mp) CRangeArray(mp), true /*fIncludesNull*/);
		CConstraintInterval *pcri = pcriChild->PciComplement(mp);
		pcriChild->Release();
		return pcri;
	}

	// col IS DISTINCT FROM non-null const
	CScalarIsDistinctFrom *popScCmp =
		CScalarIsDistinctFrom::PopConvert(pexpr->Pop());
	CRangeArray *pdrgprng =
		PciRangeFromColConstCmp(mp, popScCmp->ParseCmpType(), popScConst);
	if (NULL == pdrgprng)
	{
		return NULL;
	}

	return GPOS_NEW(mp)
		CConstraintInterval(mp, pcr, pdrgprng, true /*fIncludesNull*/);
}

//---------------------------------------------------------------------------
//	@function:
//		CConstraintInterval::PcnstrFromSingleBaseColBoolOp
//
//	@doc:
//		Create interval from scalar boolean: AND, OR, NOT
//
// 		Behaviour change with appendOr:
// 		For example input of "pexpr" containing "Or" sub expressions like below
//		+-- Or
//			+-- Or
//		 		+-- [35,45)
//				+-- [1,30)
//			+-- [45,60)
//		- If appendOr is true: {[35,45), [1,30), [45,60)} (no merging. ranges are appended as-is).
//		- If appendOr is false: {[1,30), [35,60)} (ranges are sorted and adjacent/overlapping ranges are merged).
//
//---------------------------------------------------------------------------
CConstraint *
CConstraintInterval::PcnstrFromSingleBaseColBoolOp(CMemoryPool *mp,
												   CExpression *pexpr,
												   BOOL infer_nulls_as,
												   BOOL appendOr)
{
	GPOS_ASSERT(NULL != pexpr);
	GPOS_ASSERT(CUtils::FScalarBoolOp(pexpr));
	GPOS_ASSERT(1 == pexpr->DeriveUsedColumns()->Size());

	CScalarBoolOp *popScBool = CScalarBoolOp::PopConvert(pexpr->Pop());
	CScalarBoolOp::EBoolOperator eboolop = popScBool->Eboolop();

	switch (eboolop)
	{
		case CScalarBoolOp::EboolopAnd:
			return PcnstrFromSingleBaseColBoolAnd(mp, pexpr, infer_nulls_as);

		case CScalarBoolOp::EboolopOr:
			return PcnstrFromSingleBaseColBoolOr(mp, pexpr, infer_nulls_as,
												 appendOr);

		case CScalarBoolOp::EboolopNot:
			return PcnstrFromSingleBaseColBoolNot(mp, pexpr, infer_nulls_as);
		default:
			return NULL;
	}
}

//---------------------------------------------------------------------------
//	@function:
//		CConstraintInterval::PcnstrFromSingleBaseColBoolNot
//
//	@doc:
//		Create constraint from scalar boolean NOT.
//		If the child produces an interval, use PciComplement for a tight
//		interval result.  Otherwise, wrap in CConstraintNegation.
//
//---------------------------------------------------------------------------
CConstraint *
CConstraintInterval::PcnstrFromSingleBaseColBoolNot(CMemoryPool *mp,
													CExpression *pexpr,
													BOOL infer_nulls_as)
{
	GPOS_ASSERT(NULL != pexpr);
	GPOS_ASSERT(CUtils::FScalarBoolOp(pexpr));
	GPOS_ASSERT(CScalarBoolOp::EboolopNot ==
				CScalarBoolOp::PopConvert(pexpr->Pop())->Eboolop());
	GPOS_ASSERT(1 == pexpr->DeriveUsedColumns()->Size());

	CConstraint *pcnstrChild =
		PcnstrFromSingleBaseColExpr(mp, (*pexpr)[0], !infer_nulls_as);
	if (NULL == pcnstrChild)
	{
		return NULL;
	}

	if (EctInterval == pcnstrChild->Ect())
	{
		CConstraintInterval *pciChild =
			dynamic_cast<CConstraintInterval *>(pcnstrChild);
		CConstraintInterval *pciNot = pciChild->PciComplement(mp);
		pciChild->Release();
		return pciNot;
	}

	return GPOS_NEW(mp) CConstraintNegation(mp, pcnstrChild);
}

//---------------------------------------------------------------------------
//	@function:
//		CConstraintInterval::PcnstrFromSingleBaseColBoolOr
//
//	@doc:
//		Create constraint from scalar boolean OR.
//		Children are grouped by colref. Within each group, intervals are
//		combined via union (or append). If multiple groups exist, the
//		per-group results are wrapped in a CConstraintDisjunction.
//
//---------------------------------------------------------------------------
CConstraint *
CConstraintInterval::PcnstrFromSingleBaseColBoolOr(CMemoryPool *mp,
												   CExpression *pexpr,
												   BOOL infer_nulls_as,
												   BOOL append)
{
	GPOS_ASSERT(NULL != pexpr);
	GPOS_ASSERT(CUtils::FScalarBoolOp(pexpr));
	GPOS_ASSERT(CScalarBoolOp::EboolopOr ==
				CScalarBoolOp::PopConvert(pexpr->Pop())->Eboolop());
	GPOS_ASSERT(1 == pexpr->DeriveUsedColumns()->Size());

	const ULONG arity = pexpr->Arity();
	GPOS_ASSERT(0 < arity);

	ColRefToConstraintIntervalArrayMap *interval_groups =
		GPOS_NEW(mp) ColRefToConstraintIntervalArrayMap(mp);
	CConstraintArray *result_constraints = GPOS_NEW(mp) CConstraintArray(mp);

	for (ULONG ul = 0; ul < arity; ul++)
	{
		CExpression *pexprChild = (*pexpr)[ul];

		// FALSE branch: contributes nothing — skip.
		if (CUtils::FScalarConstFalse(pexprChild))
		{
			continue;
		}

		// Child references no columns (const TRUE or any other
		// zero-column expression such as random() < 0.5):
		// the OR is unconstrained — abandon.
		if (0 == pexprChild->DeriveUsedColumns()->Size())
		{
			interval_groups->Release();
			result_constraints->Release();
			return NULL;
		}

		CConstraint *pcnstrChild =
			PcnstrFromSingleBaseColExpr(mp, pexprChild, infer_nulls_as, append);

		// If any OR branch yields no constraint, or an unbounded
		// constraint, the entire OR is unconstrained: a row may
		// match via that branch regardless of column values in
		// other branches.
		if (NULL == pcnstrChild || pcnstrChild->IsConstraintUnbounded())
		{
			CRefCount::SafeRelease(pcnstrChild);
			interval_groups->Release();
			result_constraints->Release();
			return NULL;
		}

		// Collect child constraints, grouping intervals by colref.
		if (EctInterval == pcnstrChild->Ect())
		{
			CConstraintInterval *pciChild =
				dynamic_cast<CConstraintInterval *>(pcnstrChild);
			const CColRef *pcr = pciChild->Pcr();

			CConstraintIntervalArray *interval_group =
				interval_groups->Find(pcr);
			if (NULL == interval_group)
			{
				interval_group = GPOS_NEW(mp) CConstraintIntervalArray(mp);
				interval_groups->Insert(const_cast<CColRef *>(pcr),
										interval_group);
			}
			interval_group->Append(pciChild);
		}
		// Non-interval children go directly into the result array.
		else
		{
			result_constraints->Append(pcnstrChild);
		}
	}

	// Union/append intervals within each colref group
	ColRefToConstraintIntervalArrayMapIter iter(interval_groups);
	while (iter.Advance())
	{
		CConstraintIntervalArray *interval_group =
			const_cast<CConstraintIntervalArray *>(iter.Value());
		GPOS_ASSERT(0 < interval_group->Size());

		// AddRef so the first round of pairwise reduction loop can
		// safely release the array without conflicting with the
		// interval groups map's ownership.
		interval_group->AddRef();

		// Pairwise union/append within the group
		while (interval_group->Size() > 1)
		{
			CConstraintIntervalArray *constraints =
				GPOS_NEW(mp) CConstraintIntervalArray(mp);

			ULONG length = interval_group->Size();
			ULONG ul;
			for (ul = 0; ul < length - 1; ul += 2)
			{
				CConstraintInterval *pci1 = (*interval_group)[ul];
				CConstraintInterval *pci2 = (*interval_group)[ul + 1];
				CConstraintInterval *pciCombined =
					append ? pci1->PciAppend(mp, pci2)
						   : pci1->PciUnion(mp, pci2);
				constraints->Append(pciCombined);
			}

			if (ul < length)
			{
				CConstraintInterval *pciOdd = (*interval_group)[ul];
				pciOdd->AddRef();
				constraints->Append(pciOdd);
			}
			interval_group->Release();
			interval_group = constraints;
		}

		CConstraintInterval *dest = (*interval_group)[0];
		dest->AddRef();
		result_constraints->Append(dest);
		interval_group->Release();
	}

	interval_groups->Release();

	if (0 == result_constraints->Size())
	{
		// All children were FALSE — the disjunction is unsatisfiable.
		result_constraints->Release();
		return NULL;
	}

	if (1 == result_constraints->Size())
	{
		CConstraint *pcnstr = (*result_constraints)[0];
		pcnstr->AddRef();
		result_constraints->Release();
		return pcnstr;
	}

	return GPOS_NEW(mp) CConstraintDisjunction(mp, result_constraints);
}

//---------------------------------------------------------------------------
//	@function:
//		CConstraintInterval::PcnstrFromSingleBaseColBoolAnd
//
//	@doc:
//		Create constraint from scalar boolean AND.
//		Children are grouped by colref. Within each group, intervals are
//		intersected. If a child returns NULL, it is skipped.
//		If multiple groups exist, the per-group results are wrapped in a
//		CConstraintConjunction.
//
//---------------------------------------------------------------------------
CConstraint *
CConstraintInterval::PcnstrFromSingleBaseColBoolAnd(CMemoryPool *mp,
													CExpression *pexpr,
													BOOL infer_nulls_as)
{
	GPOS_ASSERT(NULL != pexpr);
	GPOS_ASSERT(CUtils::FScalarBoolOp(pexpr));
	GPOS_ASSERT(CScalarBoolOp::EboolopAnd ==
				CScalarBoolOp::PopConvert(pexpr->Pop())->Eboolop());
	GPOS_ASSERT(1 == pexpr->DeriveUsedColumns()->Size());

	const ULONG arity = pexpr->Arity();
	GPOS_ASSERT(0 < arity);

	ColRefToConstraintIntervalArrayMap *interval_groups =
		GPOS_NEW(mp) ColRefToConstraintIntervalArrayMap(mp);
	CConstraintArray *result_constraints = GPOS_NEW(mp) CConstraintArray(mp);

	for (ULONG ul = 0; ul < arity; ul++)
	{
		CExpression *pexprChild = (*pexpr)[ul];

		// FALSE branch: entire AND is a contradiction — abandon.
		if (CUtils::FScalarConstFalse(pexprChild))
		{
			interval_groups->Release();
			result_constraints->Release();
			return NULL;
		}

		// Child references no columns (const TRUE or any other
		// zero-column expression such as random() < 0.5):
		// safe to skip in AND.
		if (0 == pexprChild->DeriveUsedColumns()->Size())
		{
			continue;
		}

		CConstraint *pcnstrChild =
			PcnstrFromSingleBaseColExpr(mp, pexprChild, infer_nulls_as);

		// Unlike OR, a NULL / unbounded branch in AND is safe to
		// skip: the conjunction of known constraints remains valid.
		if (NULL == pcnstrChild || pcnstrChild->IsConstraintUnbounded())
		{
			CRefCount::SafeRelease(pcnstrChild);
			continue;
		}

		// Collect child constraints, grouping intervals by colref.
		if (EctInterval == pcnstrChild->Ect())
		{
			CConstraintInterval *pciChild =
				dynamic_cast<CConstraintInterval *>(pcnstrChild);
			const CColRef *pcr = pciChild->Pcr();

			CConstraintIntervalArray *interval_group =
				interval_groups->Find(pcr);
			if (NULL == interval_group)
			{
				interval_group = GPOS_NEW(mp) CConstraintIntervalArray(mp);
				interval_groups->Insert(const_cast<CColRef *>(pcr),
										interval_group);
			}
			interval_group->Append(pciChild);
		}
		// Non-interval children go directly into the result array.
		else
		{
			result_constraints->Append(pcnstrChild);
		}
	}

	// Intersect intervals within each colref group sequentially.
	// Pairwise reduction (as in OR's union) is theoretically faster,
	// but the gain is small since intersection shrinks the accumulator.
	ColRefToConstraintIntervalArrayMapIter iter(interval_groups);
	while (iter.Advance())
	{
		CConstraintIntervalArray *interval_group =
			const_cast<CConstraintIntervalArray *>(iter.Value());

		GPOS_ASSERT(0 < interval_group->Size());

		CConstraintInterval *pci = (*interval_group)[0];
		pci->AddRef();
		for (ULONG ul = 1; ul < interval_group->Size(); ul++)
		{
			CConstraintInterval *pciChild = (*interval_group)[ul];
			CConstraintInterval *pciAnd = pci->PciIntersect(mp, pciChild);
			pci->Release();
			pci = pciAnd;
		}
		result_constraints->Append(pci);
	}

	interval_groups->Release();

	if (0 == result_constraints->Size())
	{
		result_constraints->Release();
		return NULL;
	}

	if (1 == result_constraints->Size())
	{
		CConstraint *pcnstr = (*result_constraints)[0];
		pcnstr->AddRef();
		result_constraints->Release();
		return pcnstr;
	}

	return GPOS_NEW(mp) CConstraintConjunction(mp, result_constraints);
}

//---------------------------------------------------------------------------
//	@function:
//		CConstraintInterval::PexprScalar
//
//	@doc:
//		Return scalar expression
//
//---------------------------------------------------------------------------
CExpression *
CConstraintInterval::PexprScalar(CMemoryPool *mp)
{
	if (NULL == m_pexprScalar)
	{
		m_pexprScalar = PexprConstructScalar(mp);
	}

	return m_pexprScalar;
}

//---------------------------------------------------------------------------
//	@function:
//		CConstraintInterval::PexprConstructScalar
//
//	@doc:
//		Construct scalar expression
//
//---------------------------------------------------------------------------
CExpression *
CConstraintInterval::PexprConstructScalar(CMemoryPool *mp) const
{
	if (FContradiction())
	{
		return CUtils::PexprScalarConstBool(mp, false /*fval*/,
											false /*is_null*/);
	}

	if (GPOS_FTRACE(EopttraceArrayConstraints))
	{
		// try creating an array IN/NOT IN expression
		CExpression *pexpr = PexprConstructArrayScalar(mp);
		if (pexpr != NULL)
		{
			return pexpr;
		}
	}

	// otherwise, we generate a disjunction of ranges
	return PexprConstructDisjunctionScalar(mp);
}

//---------------------------------------------------------------------------
//	@function:
//		CConstraintInterval::PexprConstructDisjunctionScalar
//
//	@doc:
//		Returns a disjunction of several equality or inequality expressions
//		describing this interval. Or, returns a singular expression if the
//		interval can be represented as such.
//		For example an interval containing ranges like
//			[1,1],(7,inf)
//		converts to an expression like
//			x = 1 OR x > 7
//		but an interval containing the range
//			(-inf, inf)
//		converts to a scalar true
//
//---------------------------------------------------------------------------
CExpression *
CConstraintInterval::PexprConstructDisjunctionScalar(CMemoryPool *mp) const
{
	CExpressionArray *pdrgpexpr = GPOS_NEW(mp) CExpressionArray(mp);

	const ULONG length = m_pdrgprng->Size();
	for (ULONG ul = 0; ul < length; ul++)
	{
		CRange *prange = (*m_pdrgprng)[ul];
		CExpression *pexprChild = prange->PexprScalar(mp, m_pcr);
		pdrgpexpr->Append(pexprChild);
	}

	if (1 == pdrgpexpr->Size() && CUtils::FScalarConstTrue((*pdrgpexpr)[0]))
	{
		// so far, interval covers all the not null values
		pdrgpexpr->Release();

		if (m_fIncludesNull)
		{
			return CUtils::PexprScalarConstBool(mp, true /*fval*/,
												false /*is_null*/);
		}

		return CUtils::PexprIsNotNull(mp, CUtils::PexprScalarIdent(mp, m_pcr));
	}

	if (m_fIncludesNull)
	{
		CExpression *pexprIsNull =
			CUtils::PexprIsNull(mp, CUtils::PexprScalarIdent(mp, m_pcr));
		pdrgpexpr->Append(pexprIsNull);
	}

	return CPredicateUtils::PexprDisjunction(mp, pdrgpexpr);
}

//---------------------------------------------------------------------------
//	@function:
//		CConstraintInterval::FConvertsToIn
//
//	@doc:
//		Looks for a specific pattern within the array of ranges to determine
//		if this interval can be converted into an array IN statement. The
//		pattern is like [[n,n], [m,m]] is an IN
//
//---------------------------------------------------------------------------
bool
CConstraintInterval::FConvertsToIn() const
{
	if (1 >= m_pdrgprng->Size())
	{
		return false;
	}

	bool isIN = true;
	const ULONG length = m_pdrgprng->Size();
	for (ULONG ul = 0; ul < length && isIN; ul++)
	{
		isIN &= (*m_pdrgprng)[ul]->FPoint();
	}
	return isIN;
}

//---------------------------------------------------------------------------
//	@function:
//		CConstraintInterval::FConvertsToNotIn
//
//	@doc:
//		Looks for a specific pattern within the array of ranges to determine
//		if this interval can be converted into an array NOT IN statement. The
//		pattern is like [(-inf, m), (m, n), (n, inf)]
//
//---------------------------------------------------------------------------
bool
CConstraintInterval::FConvertsToNotIn() const
{
	if (1 >= m_pdrgprng->Size())
	{
		return false;
	}

	// for this to be a NOT IN, its edges must be unbounded
	if ((*m_pdrgprng)[0]->PdatumLeft() != NULL ||
		(*m_pdrgprng)[m_pdrgprng->Size() - 1]->PdatumRight() != NULL)
	{
		return false;
	}

	// check that each range is exclusive and that the inner values are equal
	bool isNotIn = true;
	CRange *pLeftRng = (*m_pdrgprng)[0];
	CRange *pRightRng = NULL;
	const ULONG length = m_pdrgprng->Size();
	for (ULONG ul = 1; ul < length && isNotIn; ul++)
	{
		pRightRng = (*m_pdrgprng)[ul];
		isNotIn &= pLeftRng->EriRight() == CRange::EriExcluded;
		isNotIn &= pRightRng->EriLeft() == CRange::EriExcluded;
		isNotIn &= pLeftRng->FUpperBoundEqualsLowerBound(pRightRng);

		pLeftRng = pRightRng;
	}

	return isNotIn;
}

//---------------------------------------------------------------------------
//	@function:
//		CConstraintInterval::PexprConstructArrayScalar
//
//	@doc:
//		Constructs an array expression from the ranges stored in this interval.
//		It is a mistake to call this method without first detecting if the
//		stored ranges can be converted to an IN or NOT in statement. The param
//		'fIn' refers to the statement being an IN statement, and if set to false,
// 		it is considered a NOT IN statement
//
//---------------------------------------------------------------------------
CExpression *
CConstraintInterval::PexprConstructArrayScalar(CMemoryPool *mp, bool fIn) const
{
	GPOS_ASSERT(FConvertsToIn() || FConvertsToNotIn());

	ULONG ulRngs = m_pdrgprng->Size();
	IMDType::ECmpType ecmptype = IMDType::EcmptEq;
	CScalarArrayCmp::EArrCmpType earraycmptype = CScalarArrayCmp::EarrcmpAny;

	if (!fIn)
	{
		ecmptype = IMDType::EcmptNEq;
		earraycmptype = CScalarArrayCmp::EarrcmpAll;

		// if NOT IN, we skip the last range, as the right datum will be null
		ulRngs -= 1;
	}

	// loop through all of the constants in the ranges, creating an array of CScalarConst Expressions
	CExpressionArray *prngexpr = GPOS_NEW(mp) CExpressionArray(mp);

	// this method assumes IN or NOT IN which means that the ranges stored will look like either
	// [x,x], ... ,[y,y] or the NOT IN case (-inf, x),(x,y), ... ,(z,inf).
	for (ULONG ul = 0; ul < ulRngs; ul++)
	{
		IDatum *datum = (*m_pdrgprng)[ul]->PdatumRight();
		datum->AddRef();
		CScalarConst *popScConst = GPOS_NEW(mp) CScalarConst(mp, datum);
		CExpression *pexpr = GPOS_NEW(mp) CExpression(mp, popScConst);
		prngexpr->Append(pexpr);
	}

	CExpression *pexpr = CUtils::PexprScalarArrayCmp(mp, earraycmptype,
													 ecmptype, prngexpr, m_pcr);

	if (m_fIncludesNull)
	{
		CExpression *pexprIsNull =
			CUtils::PexprIsNull(mp, CUtils::PexprScalarIdent(mp, m_pcr));
		CExpression *pexprDisjuction =
			CPredicateUtils::PexprDisjunction(mp, pexpr, pexprIsNull);
		pexpr->Release();
		pexprIsNull->Release();
		pexpr = pexprDisjuction;
	}

	return pexpr;
}

//---------------------------------------------------------------------------
//	@function:
//		CConstraintInterval::PexprConstructScalar
//
//	@doc:
//		Constructs an array expression if the interval can be converted into
//		an array expression. Returns null if an array scalar cannot be
//		constructed
//
//---------------------------------------------------------------------------
CExpression *
CConstraintInterval::PexprConstructArrayScalar(CMemoryPool *mp) const
{
	if (1 >= m_pdrgprng->Size())
	{
		return NULL;
	}

	if (FConvertsToIn())
	{
		return PexprConstructArrayScalar(mp, true);
	}
	else if (FConvertsToNotIn())
	{
		return PexprConstructArrayScalar(mp, false);
	}
	else
	{
		// Does not convert to either IN or NOT IN
		return NULL;
	}
}

//---------------------------------------------------------------------------
//	@function:
//		CConstraintInterval::Pcnstr
//
//	@doc:
//		Return constraint on a given column
//
//---------------------------------------------------------------------------
CConstraint *
CConstraintInterval::Pcnstr(CMemoryPool *,	//mp,
							const CColRef *colref)
{
	if (m_pcr == colref)
	{
		this->AddRef();
		return this;
	}

	return NULL;
}

//---------------------------------------------------------------------------
//	@function:
//		CConstraintInterval::Pcnstr
//
//	@doc:
//		Return constraint on a given column set
//
//---------------------------------------------------------------------------
CConstraint *
CConstraintInterval::Pcnstr(CMemoryPool *,	//mp,
							CColRefSet *pcrs)
{
	if (pcrs->FMember(m_pcr))
	{
		this->AddRef();
		return this;
	}

	return NULL;
}

//---------------------------------------------------------------------------
//	@function:
//		CConstraintInterval::PcnstrRemapForColumn
//
//	@doc:
//		Create a copy of this interval constraint mapped to the given
//		target column.  The ranges and null-inclusion flag are shared
//		(via AddRef); only the column reference changes.
//
//---------------------------------------------------------------------------
CConstraint *
CConstraintInterval::PcnstrRemapForColumn(CMemoryPool *mp,
										  CColRef *colref) const
{
	GPOS_ASSERT(NULL != colref);
	m_pdrgprng->AddRef();
	return GPOS_NEW(mp)
		CConstraintInterval(mp, colref, m_pdrgprng, m_fIncludesNull);
}

//---------------------------------------------------------------------------
//	@function:
//		CConstraintInterval::PciIntersect
//
//	@doc:
//		Intersection with another interval
//
//---------------------------------------------------------------------------
CConstraintInterval *
CConstraintInterval::PciIntersect(CMemoryPool *mp, CConstraintInterval *pci)
{
	GPOS_ASSERT(NULL != pci);
	GPOS_ASSERT(m_pcr == pci->Pcr());

	CRangeArray *pdrgprngOther = pci->Pdrgprng();

	CRangeArray *pdrgprngNew = GPOS_NEW(mp) CRangeArray(mp);

	ULONG ulFst = 0;
	ULONG ulSnd = 0;
	const ULONG ulNumRangesFst = m_pdrgprng->Size();
	const ULONG ulNumRangesSnd = pdrgprngOther->Size();
	while (ulFst < ulNumRangesFst && ulSnd < ulNumRangesSnd)
	{
		CRange *prangeThis = (*m_pdrgprng)[ulFst];
		CRange *prangeOther = (*pdrgprngOther)[ulSnd];

		CRange *prangeNew = NULL;
		if (prangeOther->FEndsAfter(prangeThis))
		{
			prangeNew = prangeThis->PrngIntersect(mp, prangeOther);
			ulFst++;
		}
		else
		{
			prangeNew = prangeOther->PrngIntersect(mp, prangeThis);
			ulSnd++;
		}

		if (NULL != prangeNew)
		{
			pdrgprngNew->Append(prangeNew);
		}
	}

	return GPOS_NEW(mp) CConstraintInterval(
		mp, m_pcr, pdrgprngNew, m_fIncludesNull && pci->FIncludesNull());
}

//---------------------------------------------------------------------------
//	@function:
//		CConstraintInterval::PciUnion
//
//	@doc:
//		Union with another interval
//
//---------------------------------------------------------------------------
CConstraintInterval *
CConstraintInterval::PciUnion(CMemoryPool *mp, CConstraintInterval *pci)
{
	GPOS_ASSERT(NULL != pci);
	GPOS_ASSERT(m_pcr == pci->Pcr());

	CRangeArray *pdrgprngOther = pci->Pdrgprng();

	CRangeArray *pdrgprngNew = GPOS_NEW(mp) CRangeArray(mp);

	ULONG ulFst = 0;
	ULONG ulSnd = 0;
	const ULONG ulNumRangesFst = m_pdrgprng->Size();
	const ULONG ulNumRangesSnd = pdrgprngOther->Size();
	while (ulFst < ulNumRangesFst && ulSnd < ulNumRangesSnd)
	{
		CRange *prangeThis = (*m_pdrgprng)[ulFst];
		CRange *prangeOther = (*pdrgprngOther)[ulSnd];

		CRange *prangeNew = NULL;
		if (prangeOther->FEndsAfter(prangeThis))
		{
			prangeNew = prangeThis->PrngDifferenceLeft(mp, prangeOther);
			ulFst++;
		}
		else
		{
			prangeNew = prangeOther->PrngDifferenceLeft(mp, prangeThis);
			ulSnd++;
		}

		AppendOrExtend(mp, pdrgprngNew, prangeNew);
	}

	AddRemainingRanges(mp, m_pdrgprng, ulFst, pdrgprngNew);
	AddRemainingRanges(mp, pdrgprngOther, ulSnd, pdrgprngNew);

	return GPOS_NEW(mp) CConstraintInterval(
		mp, m_pcr, pdrgprngNew, m_fIncludesNull || pci->FIncludesNull());
}

//---------------------------------------------------------------------------
//	@function:
//		CConstraintInterval::PciAppend
//
//	@doc:
//		Append ranges from other interval
//		Unlike PciUnion,
//		- ranges from pci are not inserted in the ascending order
//		- overlapping ranges from pci are not merged
//		Example:
//		- this: {[35,45)}
//		- pci : {[1,35)]}
//		Result of PciAppend is {[35,45), [1,35)}. whereas PciUnion gives {[1,45)}
//
//---------------------------------------------------------------------------
CConstraintInterval *
CConstraintInterval::PciAppend(CMemoryPool *mp, CConstraintInterval *pci)
{
	GPOS_ASSERT(NULL != pci);
	GPOS_ASSERT(m_pcr == pci->Pcr());

	CRangeArray *pdrgprngOther = pci->Pdrgprng();
	CRangeArray *pdrgprngNew = GPOS_NEW(mp) CRangeArray(mp);

	AppendRemainingRanges(m_pdrgprng, 0, pdrgprngNew);
	AppendRemainingRanges(pdrgprngOther, 0, pdrgprngNew);
	return GPOS_NEW(mp) CConstraintInterval(
		mp, m_pcr, pdrgprngNew, m_fIncludesNull || pci->FIncludesNull());
}


//---------------------------------------------------------------------------
//	@function:
//		CConstraintInterval::PciDifference
//
//	@doc:
//		Difference between this interval and another interval
//
//---------------------------------------------------------------------------
CConstraintInterval *
CConstraintInterval::PciDifference(CMemoryPool *mp, CConstraintInterval *pci)
{
	GPOS_ASSERT(NULL != pci);
	GPOS_ASSERT(m_pcr == pci->Pcr());

	CRangeArray *pdrgprngOther = pci->Pdrgprng();

	CRangeArray *pdrgprngNew = GPOS_NEW(mp) CRangeArray(mp);

	ULONG ulFst = 0;
	ULONG ulSnd = 0;
	CRangeArray *pdrgprngResidual = GPOS_NEW(mp) CRangeArray(mp);
	CRange *prangeResidual = NULL;
	const ULONG ulNumRangesFst = m_pdrgprng->Size();
	const ULONG ulNumRangesSnd = pdrgprngOther->Size();
	while (ulFst < ulNumRangesFst && ulSnd < ulNumRangesSnd)
	{
		// if there is a residual range from previous iteration then use it
		CRange *prangeThis =
			(NULL == prangeResidual ? (*m_pdrgprng)[ulFst] : prangeResidual);
		CRange *prangeOther = (*pdrgprngOther)[ulSnd];

		CRange *prangeNew = NULL;
		prangeResidual = NULL;

		if (prangeOther->FEndsWithOrAfter(prangeThis))
		{
			prangeNew = prangeThis->PrngDifferenceLeft(mp, prangeOther);
			ulFst++;
		}
		else
		{
			prangeNew = PrangeDiffWithRightResidual(
				mp, prangeThis, prangeOther, &prangeResidual, pdrgprngResidual);
			ulSnd++;
		}

		AppendOrExtend(mp, pdrgprngNew, prangeNew);
	}

	if (NULL != prangeResidual)
	{
		ulFst++;
		prangeResidual->AddRef();
	}

	AppendOrExtend(mp, pdrgprngNew, prangeResidual);
	pdrgprngResidual->Release();
	AddRemainingRanges(mp, m_pdrgprng, ulFst, pdrgprngNew);

	return GPOS_NEW(mp) CConstraintInterval(
		mp, m_pcr, pdrgprngNew, m_fIncludesNull && !pci->FIncludesNull());
}

//---------------------------------------------------------------------------
//	@function:
//		CConstraintInterval::FContainsInterval
//
//	@doc:
//		Does the current interval contain the given interval?
//
//---------------------------------------------------------------------------
BOOL
CConstraintInterval::FContainsInterval(CMemoryPool *mp,
									   CConstraintInterval *pci)
{
	GPOS_ASSERT(NULL != pci);
	GPOS_ASSERT(m_pcr == pci->Pcr());

	if (IsConstraintUnbounded())
	{
		return true;
	}

	if (NULL == pci || pci->IsConstraintUnbounded() ||
		(!FIncludesNull() && pci->FIncludesNull()))
	{
		return false;
	}

	CConstraintInterval *pciDiff = pci->PciDifference(mp, this);

	// if the difference is empty, then this interval contains the given one
	BOOL fContains = pciDiff->FContradiction();
	pciDiff->Release();

	return fContains;
}

//---------------------------------------------------------------------------
//	@function:
//		CConstraintInterval::PciUnbounded
//
//	@doc:
//		Create an unbounded interval
//
//---------------------------------------------------------------------------
CConstraintInterval *
CConstraintInterval::PciUnbounded(CMemoryPool *mp, const CColRef *colref,
								  BOOL fIncludesNull)
{
	IMDId *mdid = colref->RetrieveType()->MDId();
	if (!CUtils::FConstrainableType(mdid))
	{
		return NULL;
	}

	mdid->AddRef();
	CRange *prange = GPOS_NEW(mp)
		CRange(mdid, COptCtxt::PoctxtFromTLS()->Pcomp(), NULL /*ppointLeft*/,
			   CRange::EriExcluded, NULL /*ppointRight*/, CRange::EriExcluded);

	CRangeArray *pdrgprng = GPOS_NEW(mp) CRangeArray(mp);
	pdrgprng->Append(prange);

	return GPOS_NEW(mp)
		CConstraintInterval(mp, colref, pdrgprng, fIncludesNull);
}

//---------------------------------------------------------------------------
//	@function:
//		CConstraintInterval::PciUnbounded
//
//	@doc:
//		Create an unbounded interval on any column from the given set
//
//---------------------------------------------------------------------------
CConstraintInterval *
CConstraintInterval::PciUnbounded(CMemoryPool *mp, const CColRefSet *pcrs,
								  BOOL fIncludesNull)
{
	// find the first constrainable column
	CColRefSetIter crsi(*pcrs);
	while (crsi.Advance())
	{
		CColRef *colref = crsi.Pcr();
		CConstraintInterval *pci = PciUnbounded(mp, colref, fIncludesNull);
		if (NULL != pci)
		{
			return pci;
		}
	}

	return NULL;
}

//---------------------------------------------------------------------------
//	@function:
//		CConstraintInterval::MdidType
//
//	@doc:
//		Type of this interval
//
//---------------------------------------------------------------------------
IMDId *
CConstraintInterval::MdidType()
{
	// if there is at least one range, return range type
	if (0 < m_pdrgprng->Size())
	{
		CRange *prange = (*m_pdrgprng)[0];
		return prange->MDId();
	}

	// otherwise return type of column ref
	return m_pcr->RetrieveType()->MDId();
}

//---------------------------------------------------------------------------
//	@function:
//		CConstraintInterval::PciComplement
//
//	@doc:
//		Complement of this interval
//
//---------------------------------------------------------------------------
CConstraintInterval *
CConstraintInterval::PciComplement(CMemoryPool *mp)
{
	// create an unbounded interval
	CConstraintInterval *pciUniversal =
		PciUnbounded(mp, m_pcr, true /*fIncludesNull*/);

	CConstraintInterval *pciComp = pciUniversal->PciDifference(mp, this);
	pciUniversal->Release();

	return pciComp;
}

//---------------------------------------------------------------------------
//	@function:
//		CConstraintInterval::PrangeDiffWithRightResidual
//
//	@doc:
//		Difference between two ranges on the left side only -
//		Any difference on the right side is reported as residual range
//
//		this    |----------------------|
//		prange         |-----------|
//		result  |------|
//		residual                   |---|
//---------------------------------------------------------------------------
CRange *
CConstraintInterval::PrangeDiffWithRightResidual(CMemoryPool *mp,
												 CRange *prangeFirst,
												 CRange *prangeSecond,
												 CRange **pprangeResidual,
												 CRangeArray *pdrgprngResidual)
{
	if (prangeSecond->FDisjointLeft(prangeFirst))
	{
		return NULL;
	}

	CRange *prangeRet = NULL;

	if (prangeFirst->Contains(prangeSecond))
	{
		prangeRet = prangeFirst->PrngDifferenceLeft(mp, prangeSecond);
	}

	// the part of prangeFirst that goes beyond prangeSecond
	*pprangeResidual = prangeFirst->PrngDifferenceRight(mp, prangeSecond);
	// add it to array so we can release it later on
	if (NULL != *pprangeResidual)
	{
		pdrgprngResidual->Append(*pprangeResidual);
	}

	return prangeRet;
}

//---------------------------------------------------------------------------
//	@function:
//		CConstraintInterval::AddRemainingRanges
//
//	@doc:
//		Add ranges from a source array to a destination array, starting at the
//		range with the given index
//
//---------------------------------------------------------------------------
void
CConstraintInterval::AddRemainingRanges(CMemoryPool *mp,
										CRangeArray *pdrgprngSrc, ULONG ulStart,
										CRangeArray *pdrgprngDest)
{
	const ULONG length = pdrgprngSrc->Size();
	for (ULONG ul = ulStart; ul < length; ul++)
	{
		CRange *prange = (*pdrgprngSrc)[ul];
		prange->AddRef();
		AppendOrExtend(mp, pdrgprngDest, prange);
	}
}

//---------------------------------------------------------------------------
//	@function:
//		CConstraintInterval::AddRemainingRanges
//
//	@doc:
//		Append ranges from a source array to a destination array, starting at the
//		range with the given index
//
//---------------------------------------------------------------------------
void
CConstraintInterval::AppendRemainingRanges(CRangeArray *pdrgprngSrc,
										   ULONG ulStart,
										   CRangeArray *pdrgprngDest)
{
	GPOS_ASSERT(NULL != pdrgprngDest && NULL != pdrgprngSrc);

	const ULONG length = pdrgprngSrc->Size();
	for (ULONG ul = ulStart; ul < length; ul++)
	{
		CRange *prange = (*pdrgprngSrc)[ul];
		GPOS_ASSERT(NULL != prange);
		prange->AddRef();
		pdrgprngDest->Append(prange);
	}
}

//---------------------------------------------------------------------------
//	@function:
//		CConstraintInterval::AppendOrExtend
//
//	@doc:
//		Append the given range to the array or extend the last range in that
//		array
//
//---------------------------------------------------------------------------
void
CConstraintInterval::AppendOrExtend(CMemoryPool *mp, CRangeArray *pdrgprng,
									CRange *prange)
{
	if (NULL == prange)
	{
		return;
	}

	GPOS_ASSERT(NULL != pdrgprng);

	const ULONG length = pdrgprng->Size();
	if (0 == length)
	{
		pdrgprng->Append(prange);
		return;
	}

	CRange *prangeLast = (*pdrgprng)[length - 1];
	CRange *prangeNew = prangeLast->PrngExtend(mp, prange);
	if (NULL == prangeNew)
	{
		pdrgprng->Append(prange);
	}
	else
	{
		pdrgprng->Replace(length - 1, prangeNew);
		prange->Release();
	}
}

//---------------------------------------------------------------------------
//	@function:
//		CConstraintInterval::OsPrint
//
//	@doc:
//		Debug print interval
//
//---------------------------------------------------------------------------
IOstream &
CConstraintInterval::OsPrint(IOstream &os) const
{
	os << "{";
	m_pcr->OsPrint(os);
	const ULONG length = m_pdrgprng->Size();
	os << ", ranges: ";
	for (ULONG ul = 0; ul < length; ul++)
	{
		CRange *prange = (*m_pdrgprng)[ul];
		os << *prange << " ";
	}

	if (m_fIncludesNull)
	{
		os << "[NULL] ";
	}

	os << "}";

	return os;
}

//---------------------------------------------------------------------------
//	@function:
//		CRange::PciRangeFromColConstCmp
//
//	@doc:
//		Creates an array of 1 or 2 ranges which represent the comparison to
//		a scalar.
//
//---------------------------------------------------------------------------
CRangeArray *
CConstraintInterval::PciRangeFromColConstCmp(CMemoryPool *mp,
											 IMDType::ECmpType cmp_type,
											 const CScalarConst *popsccnst)
{
	GPOS_ASSERT(CScalar::EopScalarConst == popsccnst->Eopid());

	// comparison operator
	if (IMDType::EcmptOther == cmp_type)
	{
		return NULL;
	}

	IDatum *datum = popsccnst->GetDatum();
	CRangeArray *pdrgprng = GPOS_NEW(mp) CRangeArray(mp);

	const IComparator *pcomp = COptCtxt::PoctxtFromTLS()->Pcomp();
	if (IMDType::EcmptNEq == cmp_type || IMDType::EcmptIDF == cmp_type)
	{
		// need an interval with 2 ranges
		datum->AddRef();
		pdrgprng->Append(GPOS_NEW(mp) CRange(pcomp, IMDType::EcmptL, datum));
		datum->AddRef();
		pdrgprng->Append(GPOS_NEW(mp) CRange(pcomp, IMDType::EcmptG, datum));
	}
	else
	{
		datum->AddRef();
		pdrgprng->Append(GPOS_NEW(mp) CRange(pcomp, cmp_type, datum));
	}

	return pdrgprng;
}

// EOF

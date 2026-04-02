//---------------------------------------------------------------------------
//	Greenplum Database
//	Copyright (C) 2012 EMC Corp.
//
//	@filename:
//		CConstraint.cpp
//
//	@doc:
//		Implementation of constraints
//---------------------------------------------------------------------------

#include "gpopt/base/CConstraint.h"

#include "gpos/base.h"
#include "gpos/common/CAutoRef.h"

#include "gpopt/base/CCastUtils.h"
#include "gpopt/base/CColConstraintsArrayMapper.h"
#include "gpopt/base/CColConstraintsHashMapper.h"
#include "gpopt/base/CColRefSetIter.h"
#include "gpopt/base/CColRefTable.h"
#include "gpopt/base/CColumnFactory.h"
#include "gpopt/base/CConstraintConjunction.h"
#include "gpopt/base/CConstraintDisjunction.h"
#include "gpopt/base/CConstraintInterval.h"
#include "gpopt/base/CConstraintNegation.h"
#include "gpopt/base/COptCtxt.h"
#include "gpopt/base/CUtils.h"
#include "gpopt/base/IColConstraintsMapper.h"
#include "gpopt/operators/CPredicateUtils.h"
#include "gpopt/operators/CScalarArrayCmp.h"
#include "gpopt/operators/CScalarCmp.h"
#include "gpopt/operators/CScalarFunc.h"
#include "gpopt/operators/CScalarIdent.h"
#include "gpopt/optimizer/COptimizerConfig.h"
#include "naucrates/md/IMDScalarOp.h"
#include "naucrates/md/IMDType.h"

using namespace gpopt;

FORCE_GENERATE_DBGSTR(CConstraint);

// initialize constant true
BOOL CConstraint::m_fTrue(true);

// initialize constant false
BOOL CConstraint::m_fFalse(false);

//---------------------------------------------------------------------------
//	@function:
//		CConstraint::CConstraint
//
//	@doc:
//		Ctor
//
//---------------------------------------------------------------------------
CConstraint::CConstraint(CMemoryPool *mp)
	: m_phmcontain(NULL),
	  m_mp(mp),
	  m_pcrsUsed(NULL),
	  m_pexprScalar(NULL),
	  m_pexprScalarManifested(NULL)
{
	m_phmcontain = GPOS_NEW(m_mp) ConstraintContainmentMap(m_mp);
}

//---------------------------------------------------------------------------
//	@function:
//		CConstraint::~CConstraint
//
//	@doc:
//		Dtor
//
//---------------------------------------------------------------------------
CConstraint::~CConstraint()
{
	CRefCount::SafeRelease(m_pexprScalarManifested);
	CRefCount::SafeRelease(m_pexprScalar);
	m_phmcontain->Release();
}

// Recursively walk an expression tree and replace every CScalarIdent
// that references a phantom colref with the phantom's defining
// expression.  Returns a new expression with its own refcount.
CExpression *
CConstraint::PexprManifestPhantoms(CMemoryPool *mp, CExpression *pexpr,
								   CColumnFactory *pcf)
{
	COperator *pop = pexpr->Pop();

	if (COperator::EopScalarIdent == pop->Eopid())
	{
		const CColRef *pcr = CScalarIdent::PopConvert(pop)->Pcr();
		if (CColRef::EcrtPhantom == pcr->Ecrt())
		{
			CExpression *pexprDefining = pcf->PexprGet(pcr);
			GPOS_ASSERT(NULL != pexprDefining);
			pexprDefining->AddRef();
			return pexprDefining;
		}

		pexpr->AddRef();
		return pexpr;
	}

	CExpressionArray *children = GPOS_NEW(mp) CExpressionArray(mp);
	for (ULONG ul = 0; ul < pexpr->Arity(); ul++)
	{
		children->Append(PexprManifestPhantoms(mp, (*pexpr)[ul], pcf));
	}

	pop->AddRef();
	return GPOS_NEW(mp) CExpression(mp, pop, children);
}

CExpression *
CConstraint::PexprScalarManifested(CMemoryPool *mp)
{
	// return cached result if available
	if (NULL != m_pexprScalarManifested)
	{
		return m_pexprScalarManifested;
	}

	CExpression *pexprScalar = PexprScalar(mp);

	// Check if any used column is a phantom.  If not, share
	// the same expression object — just AddRef.
	CColRefSet *pcrs = PcrsUsed();
	BOOL fContainPhantom = false;
	CColRefSetIter crsi(*pcrs);
	while (crsi.Advance())
	{
		if (CColRef::EcrtPhantom == crsi.Pcr()->Ecrt())
		{
			fContainPhantom = true;
			break;
		}
	}

	if (!fContainPhantom)
	{
		pexprScalar->AddRef();
		m_pexprScalarManifested = pexprScalar;
	}
	else
	{
		CColumnFactory *pcf = COptCtxt::PoctxtFromTLS()->Pcf();
		m_pexprScalarManifested = PexprManifestPhantoms(mp, pexprScalar, pcf);
	}

	return m_pexprScalarManifested;
}

//---------------------------------------------------------------------------
//	@function:
//		CConstraint::PcnstrFromScalarArrayCmp
//
//	@doc:
//		Create a CConstraintConjunction (NOT IN) or CConstraintDisjunction
//		(IN) of per-element CConstraintInterval objects from a scalar
//		array comparison expression ("scalar op ANY/ALL (array)").
//		This is the fallback path when PcnstrIntervalFromScalarArrayCmp
//		(which produces a single sorted interval) is not available.
//
//---------------------------------------------------------------------------
CConstraint *
CConstraint::PcnstrFromScalarArrayCmp(CMemoryPool *mp, CExpression *pexpr,
									  BOOL infer_nulls_as)
{
	GPOS_ASSERT(NULL != pexpr);
	GPOS_ASSERT(CUtils::FScalarArrayCmp(pexpr));

	// Obtain the underlying array, stripping ScalarArrayCoerceExpr if
	// present, then verify all elements are const.
	CExpression *pexprArray = CUtils::PexprScalarArrayChild(pexpr);
	if (!CUtils::FScalarConstArray(pexprArray))
	{
		return NULL;
	}

	CScalarArrayCmp *popScArrayCmp = CScalarArrayCmp::PopConvert(pexpr->Pop());
	CScalarArrayCmp::EArrCmpType earrccmpt = popScArrayCmp->Earrcmpt();
	GPOS_ASSERT(CScalarArrayCmp::EarrcmpAny == earrccmpt ||
				CScalarArrayCmp::EarrcmpAll == earrccmpt);

	// unsupported comparison operator for constraint derivation
	IMDType::ECmpType cmp_type = CUtils::ParseCmpType(popScArrayCmp->MdIdOp());
	if (IMDType::EcmptOther == cmp_type)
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

	// --- Process the array side ---
	const ULONG arity = CUtils::UlScalarArrayArity(pexprArray);

	// When array size exceeds the constraint derivation threshold,
	// don't expand it into a DNF and don't derive constraints
	COptimizerConfig *optimizer_config =
		COptCtxt::PoctxtFromTLS()->GetOptimizerConfig();
	ULONG array_expansion_threshold =
		optimizer_config->GetHint()->UlArrayExpansionThreshold();

	if (arity > array_expansion_threshold)
	{
		return NULL;
	}

	if (0 == arity)
	{
		if (earrccmpt == CScalarArrayCmp::EarrcmpAny)
		{
			CRangeArray *emptyRangeArray = GPOS_NEW(mp) CRangeArray(mp);
			// comparing with an empty array for any ANY comparison produces
			// a "false" constraint represented by an empty CConstraintInterval
			return GPOS_NEW(mp) CConstraintInterval(mp, pcr, emptyRangeArray,
													false /*includes NULL*/);
		}

		// for an ALL comparison with an empty array, don't do further
		// processing as we won't do simplification anyway
		return NULL;
	}

	CConstraintArray *pdrgpcnstr = GPOS_NEW(mp) CConstraintArray(mp);

	for (ULONG ul = 0; ul < arity; ul++)
	{
		CScalarConst *popScConst =
			CUtils::PScalarArrayConstChildAt(pexprArray, ul);

		// OpFamily check on the const side.
		// Even though we can physically reach the datum under a cast, the
		// comparison semantics between the constant's original type and the
		// operator's opfamily may be incompatible: the operator compares
		// values in its opfamily's ordering, and the unwrapped constant's
		// type may define a different ordering.  Unlike the column side,
		// where an opfamily mismatch lets us fall back to a phantom column,
		// there is no such fallback for constants — so we bail out.
		if (0 == ul &&
			GPOS_FTRACE(EopttraceConsiderOpfamiliesForDistribution) &&
			!CPredicateUtils::FOpInOpfamily(popScConst, pexpr,
											IMDIndex::EmdindBtree))
		{
			return NULL;
		}

		CConstraintInterval *pci =
			CConstraintInterval::PciIntervalFromColConstCmp(
				mp, const_cast<CColRef *>(pcr), cmp_type, popScConst,
				infer_nulls_as);
		pdrgpcnstr->Append(pci);
	}

	if (earrccmpt == CScalarArrayCmp::EarrcmpAny)
	{
		// predicate is of the form 'A IN (1,2,3)'
		// return a disjunction of ranges {[1,1], [2,2], [3,3]}
		return GPOS_NEW(mp) CConstraintDisjunction(mp, pdrgpcnstr);
	}

	// predicate is of the form 'A NOT IN (1,2,3)'
	// return a conjunctive negation on {[1,1], [2,2], [3,3]}
	return GPOS_NEW(mp) CConstraintConjunction(mp, pdrgpcnstr);
}

// Recursively check whether an expression tree is eligible for
// phantom column creation.  A phantom represents a scalar
// expression on a single base column (e.g. a+1, cast(a), func(a))
// and enables constraint derivation and predicate inference on
// computed values.
//
// Only a conservative set of deterministic, row-level scalar
// operators is allowed.  Anything else — subqueries, aggregates,
// window functions, boolean logic, case/switch, etc. — is
// rejected, because these either operate over sets, have
// non-trivial control flow, or contain relational children that
// make them unsuitable for interval constraint construction.
//
// This allowlist may be widened in the future as we validate
// additional operator types for correctness in the constraint
// framework.
static BOOL
FPhantomEligible(CExpression *pexpr)
{
	COperator::EOperatorId eopid = pexpr->Pop()->Eopid();

	switch (eopid)
	{
		// Leaf cases: no children to recurse into.
		case COperator::EopScalarIdent:
		case COperator::EopScalarConst:
			return true;

		// Deterministic scalar operators commonly found in filter
		// predicates and join conditions.  Each takes one or more
		// scalar children and produces a deterministic scalar value
		// with no relational semantics.
		// Future candidates to consider before opening other types:
		//   EopScalarCoerceViaIO      — I/O coercion (text round-trip)
		//   EopScalarCoerceToDomain   — domain constraint validation
		//   EopScalarArrayCoerceExpr  — per-element array coercion
		// These three coerce operators are value-semantically eligible
		// for phantom wrapping, but their Matches() implementations
		// currently compare presentation-only fields (Location, and the
		// CoercionForm Ecf), so two occurrences of the same coerced
		// expression at different source positions or with different
		// display syntax fail to dedup in CColumnFactory::PcrGet.  That
		// produces multiple phantoms for what is logically a single
		// expression and breaks inference across predicates (e.g. a
		// join key that uses text::int never connects to a WHERE clause
		// that also uses text::int).  Until Matches() is corrected to
		// ignore Location/Ecf — matching the upstream Postgres
		// convention that these fields carry no semantic meaning — we
		// keep these operators out of the allowlist to avoid silently
		// emitting weaker constraints than expected.
		case COperator::EopScalarCast:
		case COperator::EopScalarOp:
		{
			for (ULONG ul = 0; ul < pexpr->Arity(); ul++)
			{
				if (!FPhantomEligible((*pexpr)[ul]))
				{
					return false;
				}
			}
			return true;
		}

		case COperator::EopScalarFunc:
		{
			CScalarFunc *popFunc = CScalarFunc::PopConvert(pexpr->Pop());
			if (IMDFunction::EfsVolatile == popFunc->EfsGetFunctionStability())
			{
				return false;
			}

			for (ULONG ul = 0; ul < pexpr->Arity(); ul++)
			{
				if (!FPhantomEligible((*pexpr)[ul]))
				{
					return false;
				}
			}
			return true;
		}

		// Reject everything else: subqueries, window funcs, aggs, etc.
		default:
			return false;
	}
}


//---------------------------------------------------------------------------
//	@function:
//		CConstraint::GetColrefForConstraint
//
//	@doc:
//		Resolve a column-side expression to a CColRef suitable for
//		constraint building.
//
//		pexprCol is the column-side expression (first child of the
//		comparison).  pexpr is the comparison expression
//		(CScalarCmp, CScalarArrayCmp, CScalarIsDistinctFrom, or
//		CScalarNullTest).
//
//		The opfamily check ensures that the comparison operator is
//		compatible with the resolved column's type.  Without this,
//		a custom operator, say |=| for absolute-value equality, would
//		be misinterpreted: a |=| 1 matches a=1 AND a=-1, but
//		we incorrectly derive [1,1].
//		For null tests (CScalarNullTest), the opfamily check is
//		skipped since null tests have no comparison operator.
//
//		Resolution order:
//		1. Bare ident: use the table column directly.
//		2. Binary-coercible cast of ident: strip the cast and check
//		   the underlying ident's opfamily.  If it matches, use the
//		   table column.
//		3. Phantom fallback: create a phantom column for the
//		   expression.
//
//		Returns NULL if no suitable column can be resolved or the
//		opfamily check fails.
//
//---------------------------------------------------------------------------
const CColRef *
CConstraint::GetColrefForConstraint(CExpression *pexprCol, CExpression *pexpr,
									IMDIndex::EmdindexType access_method)
{
	GPOS_ASSERT(NULL != pexprCol);
	GPOS_ASSERT(NULL != pexpr);
	GPOS_ASSERT(CUtils::FScalarCmp(pexpr) || CUtils::FScalarArrayCmp(pexpr) ||
				CPredicateUtils::FIDF(pexpr) || CUtils::FScalarNullTest(pexpr));

	// Early bail-out: the column-side expression's output type must
	// be constrainable (i.e., support interval construction).  For a
	// cast of ident, the output type is the cast's target type; if
	// that is constrainable and the underlying ident also passes the
	// opfamily check below, the ident's own type is implicitly
	// constrainable too (same opfamily ⇒ compatible type).
	if (!CUtils::FConstrainableType(
			CScalar::PopConvert(pexprCol->Pop())->MdidType()))
	{
		return NULL;
	}

	// Early bail-out: if the column-side expression's output type
	// doesn't belong to the comparison operator's opfamily, we
	// cannot build a correct constraint.  Null tests are exempt.
	//
	// Example: a custom operator |=| (absolute-value equality)
	// where a |=| 1 matches both a=1 and a=-1.  Without this
	// check we would incorrectly derive a [1,1] constraint.
	BOOL fCheckOpfamily =
		!CUtils::FScalarNullTest(pexpr) &&
		GPOS_FTRACE(EopttraceConsiderOpfamiliesForDistribution);
	if (fCheckOpfamily &&
		!CPredicateUtils::FOpInOpfamily(pexprCol, pexpr, access_method))
	{
		return NULL;
	}

	// Case 1: bare ident
	if (CUtils::FScalarIdent(pexprCol))
	{
		return CScalarIdent::PopConvert(pexprCol->Pop())->Pcr();
	}

	// Case 2: binary-coercible cast of ident — strip the cast and
	// check the underlying ident's opfamily against the operator.
	// Using the underlying ident's colref for constraint derivation
	// is conditioned on passing the opfamily check.
	if (CCastUtils::FBinaryCoercibleCastedScId(pexprCol))
	{
		CExpression *pexprIdent = (*pexprCol)[0];
		const CColRef *pcrTable =
			CScalarIdent::PopConvert(pexprIdent->Pop())->Pcr();

		if (!fCheckOpfamily ||
			CPredicateUtils::FOpInOpfamily(pexprIdent, pexpr, access_method))
		{
			return pcrTable;
		}
	}

	// Case 3: expression dependent on a single non-system column —
	// create a phantom.  The phantom inherits the compatibility with
	// the operator's opfamily.
	if (!GPOS_FTRACE(EopttraceExpressionConstraints) ||
		!FPhantomEligible(pexprCol))
	{
		return NULL;
	}

	CColRefSet *pcrs = pexprCol->DeriveUsedColumns();
	if (1 == pcrs->Size())
	{
		CColRef *pcrBase = pcrs->PcrFirst();
		if (!pcrBase->IsSystemCol())
		{
			CMDAccessor *mda = COptCtxt::PoctxtFromTLS()->Pmda();
			CColumnFactory *pcf = COptCtxt::PoctxtFromTLS()->Pcf();
			return pcf->PcrGet(pexprCol, pcrBase, mda);
		}
	}

	return NULL;
}

//---------------------------------------------------------------------------
//	@function:
//		CConstraint::PcnstrFromScalarExpr
//
//	@doc:
//		Create constraint from scalar expression and pass back any discovered
//		equivalence classes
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
CConstraint::PcnstrFromScalarExpr(
	CMemoryPool *mp, CExpression *pexpr,
	CColRefSetArray **ppdrgpcrs,  // output equivalence classes
	BOOL infer_nulls_as, BOOL appendOr)
{
	GPOS_ASSERT(NULL != pexpr);
	GPOS_ASSERT(pexpr->Pop()->FScalar());
	GPOS_ASSERT(NULL != ppdrgpcrs);
	GPOS_ASSERT(NULL == *ppdrgpcrs);

	CColRefSet *pcrs = pexpr->DeriveUsedColumns();
	ULONG num_cols = pcrs->Size();

	if (0 == num_cols)
	{
		// TODO:  - May 29, 2012: in case of an expr with no columns (e.g. 1 < 2),
		// possibly evaluate the expression, and return a "TRUE" or "FALSE" constraint
		return NULL;
	}

	// ANY/EXISTS subquery constraints are handled regardless of how
	// many outer references they carry, so handle this before the
	// single-vs-multi column split.
	if (COperator::EopScalarSubqueryAny == pexpr->Pop()->Eopid() ||
		COperator::EopScalarSubqueryExists == pexpr->Pop()->Eopid())
	{
		return PcnstrFromExistsAnySubquery(mp, pexpr, ppdrgpcrs);
	}

	// Single-column expressions are handled on a dedicated path:
	// it is lighter weight (no equivalence class bookkeeping), and
	// the vast majority of such expressions yield a compact interval
	// constraint directly.
	if (1 == num_cols)
	{
		CColRef *colref = pcrs->PcrFirst();
		if (!CUtils::FConstrainableType(colref->RetrieveType()->MDId()))
		{
			return NULL;
		}

		CConstraint *pcnstr = CConstraintInterval::PcnstrFromSingleBaseColExpr(
			mp, pexpr, infer_nulls_as, appendOr);

		// Second pass for ScalarArrayCmp: if the first pass
		// (PcnstrFromSingleBaseColExpr) did not produce a constraint —
		// typically because EopttraceArrayConstraints is disabled —
		// fall back to PcnstrFromScalarArrayCmp, which builds a
		// CConstraintConjunction / CConstraintDisjunction of
		// per-element intervals.  When the GUC is enabled, the first
		// pass already covers the same ground with a more compact
		// sorted interval, so this fallback is unlikely to add value.
		if (NULL == pcnstr && CUtils::FScalarArrayCmp(pexpr))
		{
			pcnstr = PcnstrFromScalarArrayCmp(mp, pexpr, infer_nulls_as);
		}

		if (NULL != pcnstr)
		{
			*ppdrgpcrs = GPOS_NEW(mp) CColRefSetArray(mp);
			AddColumnToEquivClasses(mp, colref, *ppdrgpcrs);
		}
		return pcnstr;
	}

	// Multi-column expressions: process by operator type.
	switch (pexpr->Pop()->Eopid())
	{
		case COperator::EopScalarBoolOp:
			return PcnstrFromScalarBoolOp(mp, pexpr, ppdrgpcrs, infer_nulls_as);

		case COperator::EopScalarCmp:
			return PcnstrFromScalarCmp(mp, pexpr, ppdrgpcrs, infer_nulls_as);

		case COperator::EopScalarNAryJoinPredList:
			// return the constraints of the inner join predicates
			return PcnstrFromScalarExpr(mp, (*pexpr)[0], ppdrgpcrs,
										infer_nulls_as, appendOr);

		default:
			return NULL;
	}
}

//---------------------------------------------------------------------------
//	@function:
//		CConstraint::PcnstrConjunction
//
//	@doc:
//		Create conjunction from array of constraints
//
//---------------------------------------------------------------------------
CConstraint *
CConstraint::PcnstrConjunction(CMemoryPool *mp, CConstraintArray *pdrgpcnstr)
{
	return PcnstrConjDisj(mp, pdrgpcnstr, true /*fConj*/);
}

//---------------------------------------------------------------------------
//	@function:
//		CConstraint::PcnstrDisjunction
//
//	@doc:
//		Create disjunction from array of constraints
//
//---------------------------------------------------------------------------
CConstraint *
CConstraint::PcnstrDisjunction(CMemoryPool *mp, CConstraintArray *pdrgpcnstr)
{
	return PcnstrConjDisj(mp, pdrgpcnstr, false /*fConj*/);
}

//---------------------------------------------------------------------------
//	@function:
//		CConstraint::PcnstrConjDisj
//
//	@doc:
//		Create conjunction/disjunction from array of constraints
//
//---------------------------------------------------------------------------
CConstraint *
CConstraint::PcnstrConjDisj(CMemoryPool *mp, CConstraintArray *pdrgpcnstr,
							BOOL fConj)
{
	GPOS_ASSERT(NULL != pdrgpcnstr);

	CConstraint *pcnstr = NULL;

	const ULONG length = pdrgpcnstr->Size();

	switch (length)
	{
		case 0:
		{
			pdrgpcnstr->Release();
			break;
		}

		case 1:
		{
			pcnstr = (*pdrgpcnstr)[0];
			pcnstr->AddRef();
			pdrgpcnstr->Release();
			break;
		}

		default:
		{
			if (fConj)
			{
				pcnstr = GPOS_NEW(mp) CConstraintConjunction(mp, pdrgpcnstr);
			}
			else
			{
				pcnstr = GPOS_NEW(mp) CConstraintDisjunction(mp, pdrgpcnstr);
			}
		}
	}

	return pcnstr;
}

//---------------------------------------------------------------------------
//	@function:
//		CConstraint::AddColumnToEquivClasses
//
//	@doc:
//		Add column as a new equivalence class, if it is not already in one of the
//		existing equivalence classes
//
//---------------------------------------------------------------------------
void
CConstraint::AddColumnToEquivClasses(CMemoryPool *mp, const CColRef *colref,
									 CColRefSetArray *ppdrgpcrs)
{
	const ULONG length = ppdrgpcrs->Size();
	for (ULONG ul = 0; ul < length; ul++)
	{
		CColRefSet *pcrs = (*ppdrgpcrs)[ul];
		if (pcrs->FMember(colref))
		{
			return;
		}
	}

	CColRefSet *pcrsNew = GPOS_NEW(mp) CColRefSet(mp);
	pcrsNew->Include(colref);

	ppdrgpcrs->Append(pcrsNew);
}

//---------------------------------------------------------------------------
//	@function:
//		CConstraint::PcnstrFromScalarCmp
//
//	@doc:
//		Create constraint from scalar comparison
//
//---------------------------------------------------------------------------
CConstraint *
CConstraint::PcnstrFromScalarCmp(
	CMemoryPool *mp, CExpression *pexpr,
	CColRefSetArray **ppdrgpcrs,  // output equivalence classes
	BOOL infer_nulls_as)
{
	GPOS_ASSERT(NULL != pexpr);
	GPOS_ASSERT(CUtils::FScalarCmp(pexpr));
	GPOS_ASSERT(NULL != ppdrgpcrs);
	GPOS_ASSERT(NULL == *ppdrgpcrs);

	CExpression *pexprLeft = (*pexpr)[0];
	CExpression *pexprRight = (*pexpr)[1];

	// Resolve both sides to colrefs using hash opfamily, since
	// equivalence classes derived here can be used for hash joins.
	const CColRef *pcrLeft =
		GetColrefForConstraint(pexprLeft, pexpr, IMDIndex::EmdindHash);
	const CColRef *pcrRight =
		GetColrefForConstraint(pexprRight, pexpr, IMDIndex::EmdindHash);

	if (NULL == pcrLeft || NULL == pcrRight)
	{
		return NULL;
	}

	// We consider one side to contain NULLs if
	// (1) NULLs evaluate to true, and
	// (2) that side is a table column and is nullable, or, that side
	// is a phantom column, for which we conservatively assume it
	// could contain NULLs.
	BOOL pcrLeftIncludesNull =
		infer_nulls_as &&
		(CColRef::EcrtPhantom == pcrLeft->Ecrt() ||
		 (CColRef::EcrtTable == pcrLeft->Ecrt() &&
		  CColRefTable::PcrConvert(const_cast<CColRef *>(pcrLeft))
			  ->IsNullable()));

	BOOL pcrRightIncludesNull =
		infer_nulls_as &&
		(CColRef::EcrtPhantom == pcrRight->Ecrt() ||
		 (CColRef::EcrtTable == pcrRight->Ecrt() &&
		  CColRefTable::PcrConvert(const_cast<CColRef *>(pcrRight))
			  ->IsNullable()));

	// Only generate Equivalence Class if neither side contains
	// NULLs.
	*ppdrgpcrs = GPOS_NEW(mp) CColRefSetArray(mp);
	if (CPredicateUtils::IsEqualityOp(pexpr) && !pcrLeftIncludesNull &&
		!pcrRightIncludesNull)
	{
		CColRefSet *pcrsNew = GPOS_NEW(mp) CColRefSet(mp);
		pcrsNew->Include(pcrLeft);
		pcrsNew->Include(pcrRight);
		(*ppdrgpcrs)->Append(pcrsNew);
	}

	// If the data type isn't constrainable, return no constraints
	if (!CUtils::FConstrainableType(pcrLeft->RetrieveType()->MDId()) ||
		!CUtils::FConstrainableType(pcrRight->RetrieveType()->MDId()))
	{
		return NULL;
	}

	// Otherwise, return unbounded constraints
	CConstraintArray *pdrgpcnstr = GPOS_NEW(mp) CConstraintArray(mp);
	pdrgpcnstr->Append(
		CConstraintInterval::PciUnbounded(mp, pcrLeft, pcrLeftIncludesNull));
	pdrgpcnstr->Append(
		CConstraintInterval::PciUnbounded(mp, pcrRight, pcrRightIncludesNull));
	return CConstraint::PcnstrConjunction(mp, pdrgpcnstr);
}

//---------------------------------------------------------------------------
//	@function:
//		CConstraint::PcnstrFromScalarBoolOp
//
//	@doc:
//		Create constraint from scalar boolean expression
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
CConstraint::PcnstrFromScalarBoolOp(
	CMemoryPool *mp, CExpression *pexpr,
	CColRefSetArray **ppdrgpcrs,  // output equivalence classes
	BOOL infer_nulls_as, BOOL appendOr)
{
	GPOS_ASSERT(NULL != pexpr);
	GPOS_ASSERT(CUtils::FScalarBoolOp(pexpr));
	GPOS_ASSERT(NULL != ppdrgpcrs);
	GPOS_ASSERT(NULL == *ppdrgpcrs);

	const ULONG arity = pexpr->Arity();

	// Large IN/NOT IN lists that can not be converted into
	// CScalarArrayCmp, are expanded into its disjunctive normal form,
	// represented by a large boolean expression tree.
	// For instance constructs of the form:
	// "(expression1, expression2) scalar op ANY/ALL ((const-x1,const-y1), ... (const-xn,const-yn))"
	// Deriving constraints from this is quite expensive; hence don't
	// bother when the arity of OR exceeds the threshold
	COptimizerConfig *optimizer_config =
		COptCtxt::PoctxtFromTLS()->GetOptimizerConfig();
	ULONG array_expansion_threshold =
		optimizer_config->GetHint()->UlArrayExpansionThreshold();

	if (CPredicateUtils::FOr(pexpr) && arity > array_expansion_threshold)
	{
		return NULL;
	}

	*ppdrgpcrs = GPOS_NEW(mp) CColRefSetArray(mp);
	CConstraintArray *pdrgpcnstr = GPOS_NEW(mp) CConstraintArray(mp);

	for (ULONG ul = 0; ul < arity; ul++)
	{
		CColRefSetArray *pdrgpcrsChild = NULL;
		CConstraint *pcnstrChild = PcnstrFromScalarExpr(
			mp, (*pexpr)[ul], &pdrgpcrsChild, infer_nulls_as, appendOr);
		if (NULL == pcnstrChild || pcnstrChild->IsConstraintUnbounded())
		{
			CRefCount::SafeRelease(pcnstrChild);
			CRefCount::SafeRelease(pdrgpcrsChild);
			if (CPredicateUtils::FOr(pexpr))
			{
				pdrgpcnstr->Release();
				return NULL;
			}
			continue;
		}
		GPOS_ASSERT(NULL != pdrgpcrsChild);

		pdrgpcnstr->Append(pcnstrChild);
		CColRefSetArray *pdrgpcrsMerged =
			PdrgpcrsMergeFromBoolOp(mp, pexpr, *ppdrgpcrs, pdrgpcrsChild);

		(*ppdrgpcrs)->Release();
		*ppdrgpcrs = pdrgpcrsMerged;
		pdrgpcrsChild->Release();
	}

	const ULONG length = pdrgpcnstr->Size();
	if (0 == length)
	{
		pdrgpcnstr->Release();
		return NULL;
	}

	if (1 == length)
	{
		CConstraint *pcnstrChild = (*pdrgpcnstr)[0];
		pcnstrChild->AddRef();
		pdrgpcnstr->Release();

		if (CPredicateUtils::FNot(pexpr))
		{
			return GPOS_NEW(mp) CConstraintNegation(mp, pcnstrChild);
		}

		return pcnstrChild;
	}

	// we know we have more than one child
	if (CPredicateUtils::FAnd(pexpr))
	{
		return GPOS_NEW(mp) CConstraintConjunction(mp, pdrgpcnstr);
	}

	if (CPredicateUtils::FOr(pexpr))
	{
		return GPOS_NEW(mp) CConstraintDisjunction(mp, pdrgpcnstr);
	}

	return NULL;
}

// create constraint from EXISTS/ANY scalar subquery
CConstraint *
CConstraint::PcnstrFromExistsAnySubquery(CMemoryPool *mp, CExpression *pexpr,
										 CColRefSetArray **ppdrgpcrs)
{
	GPOS_ASSERT(NULL != pexpr);

	if (!CUtils::FCorrelatedExistsAnySubquery(pexpr))
	{
		return NULL;
	}

	CExpression *pexprRel = (*pexpr)[0];
	GPOS_ASSERT(pexprRel->Pop()->FLogical());

	CPropConstraint *ppc = pexprRel->DerivePropertyConstraint();
	if (ppc == NULL)
	{
		return NULL;
	}

	*ppdrgpcrs = GPOS_NEW(mp) CColRefSetArray(mp);
	CConstraintArray *pdrgpcnstr = GPOS_NEW(mp) CConstraintArray(mp);
	CColRefSet *outRefs = pexprRel->DeriveOuterReferences();
	CColRefSetIter crsi(*outRefs);

	while (crsi.Advance())
	{
		CColRef *colref = crsi.Pcr();

		// Direct path: outer-ref colref is itself a member of an
		// equiv class with a bounded constraint. Take it only when
		// ALL of the following hold:
		//   1. equiv class exists,
		//   2. equiv class is non-empty,
		//   3. extracted constraint on the equiv set is non-NULL,
		//   4. that constraint is bounded.
		// Otherwise, fall through to the phantom fallback below
		// (we never want a partial direct-path failure to silently
		// skip the phantom inference).
		CColRefSet *equivOutRefs = ppc->PcrsEquivClass(colref);
		CConstraint *cnstr4Outer =
			(NULL != equivOutRefs && equivOutRefs->Size() > 0)
				? ppc->Pcnstr()->Pcnstr(mp, equivOutRefs)
				: NULL;
		if (NULL != equivOutRefs && equivOutRefs->Size() > 0 &&
			NULL != cnstr4Outer && !cnstr4Outer->IsConstraintUnbounded())
		{
			CConstraint *cnstrCol =
				cnstr4Outer->PcnstrRemapForColumn(mp, colref);
			pdrgpcnstr->Append(cnstrCol);
			cnstr4Outer->Release();
			AddColumnToEquivClasses(mp, colref, *ppdrgpcrs);
			continue;
		}
		CRefCount::SafeRelease(cnstr4Outer);

		// Phantom fallback: colref itself didn't yield a usable
		// constraint, but a phantom of it (e.g. P = colref + 1)
		// might be in an equiv class with a bounded constraint.
		// Treat each such phantom P as the "outer surrogate" --
		// structurally symmetric to the direct path with P in place
		// of colref. We remap the constraint on P plus {P} as a
		// singleton equiv class, so the consumer
		// (PexprScalarMappedFromPhantomEquivCols) can
		// later bridge colref -> P via pcf->PcrsPhantoms(colref)
		// and manifest P into its defining expression before
		// producing the final predicate (e.g. (colref + 1) = 1
		// instead of colref = 1).
		CColumnFactory *pcf = COptCtxt::PoctxtFromTLS()->Pcf();
		const CColRefSet *pcrsPhantomsOfOuter = pcf->PcrsPhantoms(colref);
		if (NULL == pcrsPhantomsOfOuter)
		{
			continue;
		}
		CColRefSetIter crsiPhantom(*pcrsPhantomsOfOuter);
		while (crsiPhantom.Advance())
		{
			CColRef *pcrPhantom = crsiPhantom.Pcr();
			CColRefSet *equivPhantom = ppc->PcrsEquivClass(pcrPhantom);
			CConstraint *cnstr4Phantom =
				(NULL != equivPhantom && equivPhantom->Size() > 1)
					? ppc->Pcnstr()->Pcnstr(mp, equivPhantom)
					: NULL;
			if (NULL == equivPhantom || equivPhantom->Size() <= 1 ||
				NULL == cnstr4Phantom || cnstr4Phantom->IsConstraintUnbounded())
			{
				CRefCount::SafeRelease(cnstr4Phantom);
				continue;
			}

			CConstraint *cnstrPhantomCol =
				cnstr4Phantom->PcnstrRemapForColumn(mp, pcrPhantom);
			pdrgpcnstr->Append(cnstrPhantomCol);
			cnstr4Phantom->Release();
			AddColumnToEquivClasses(mp, pcrPhantom, *ppdrgpcrs);
		}
	}

	return CConstraint::PcnstrConjunction(mp, pdrgpcnstr);
}

//---------------------------------------------------------------------------
//	@function:
//		CConstraint::PdrgpcrsMergeFromBoolOp
//
//	@doc:
//		Merge equivalence classes coming from children of a bool op
//
//---------------------------------------------------------------------------
CColRefSetArray *
CConstraint::PdrgpcrsMergeFromBoolOp(CMemoryPool *mp, CExpression *pexpr,
									 CColRefSetArray *pdrgpcrsFst,
									 CColRefSetArray *pdrgpcrsSnd)
{
	GPOS_ASSERT(NULL != pexpr);
	GPOS_ASSERT(CUtils::FScalarBoolOp(pexpr));
	GPOS_ASSERT(NULL != pdrgpcrsFst);
	GPOS_ASSERT(NULL != pdrgpcrsSnd);

	if (CPredicateUtils::FAnd(pexpr))
	{
		// merge with the equivalence classes we have so far
		return CUtils::PdrgpcrsMergeEquivClasses(mp, pdrgpcrsFst, pdrgpcrsSnd);
	}

	if (CPredicateUtils::FOr(pexpr))
	{
		// in case of an OR, an equivalence class must be coming from all
		// children to be part of the output
		return CUtils::PdrgpcrsIntersectEquivClasses(mp, pdrgpcrsFst,
													 pdrgpcrsSnd);
	}

	GPOS_ASSERT(CPredicateUtils::FNot(pexpr));
	return GPOS_NEW(mp) CColRefSetArray(mp);
}

//---------------------------------------------------------------------------
//	@function:
//		CConstraint::PdrgpcnstrOnColumn
//
//	@doc:
//		Return a subset of the given constraints which reference the
//		given column
//
//---------------------------------------------------------------------------
CConstraintArray *
CConstraint::PdrgpcnstrOnColumn(
	CMemoryPool *mp, CConstraintArray *pdrgpcnstr, CColRef *colref,
	BOOL fExclusive	 // returned constraints must reference ONLY the given col
)
{
	CConstraintArray *pdrgpcnstrSubset = GPOS_NEW(mp) CConstraintArray(mp);

	const ULONG length = pdrgpcnstr->Size();

	for (ULONG ul = 0; ul < length; ul++)
	{
		CConstraint *pcnstr = (*pdrgpcnstr)[ul];
		CColRefSet *pcrs = pcnstr->PcrsUsed();

		// if the fExclusive flag is true, then colref must be the only column
		if (pcrs->FMember(colref) && (!fExclusive || 1 == pcrs->Size()))
		{
			pcnstr->AddRef();
			pdrgpcnstrSubset->Append(pcnstr);
		}
	}

	return pdrgpcnstrSubset;
}

//---------------------------------------------------------------------------
//	@function:
//		CConstraint::PexprScalarConjDisj
//
//	@doc:
//		Construct a conjunction or disjunction scalar expression from an
//		array of constraints
//
//---------------------------------------------------------------------------
CExpression *
CConstraint::PexprScalarConjDisj(CMemoryPool *mp, CConstraintArray *pdrgpcnstr,
								 BOOL fConj) const
{
	CExpressionArray *pdrgpexpr = GPOS_NEW(mp) CExpressionArray(mp);

	const ULONG length = pdrgpcnstr->Size();
	for (ULONG ul = 0; ul < length; ul++)
	{
		CExpression *pexpr = (*pdrgpcnstr)[ul]->PexprScalar(mp);
		pexpr->AddRef();
		pdrgpexpr->Append(pexpr);
	}

	if (fConj)
	{
		return CPredicateUtils::PexprConjunction(mp, pdrgpexpr);
	}

	return CPredicateUtils::PexprDisjunction(mp, pdrgpexpr);
}

//---------------------------------------------------------------------------
//	@function:
//		CConstraint::PdrgpcnstrFlatten
//
//	@doc:
//		Flatten an array of constraints to be used as children for a conjunction
//		or disjunction. If any of these children is of the same type then use
//		its children directly instead of having multiple levels of the same type
//
//---------------------------------------------------------------------------
CConstraintArray *
CConstraint::PdrgpcnstrFlatten(CMemoryPool *mp, CConstraintArray *pdrgpcnstr,
							   EConstraintType ect) const
{
	CConstraintArray *pdrgpcnstrNew = GPOS_NEW(mp) CConstraintArray(mp);

	const ULONG length = pdrgpcnstr->Size();
	for (ULONG ul = 0; ul < length; ul++)
	{
		CConstraint *pcnstrChild = (*pdrgpcnstr)[ul];
		EConstraintType ectChild = pcnstrChild->Ect();

		if (EctConjunction == ectChild && EctConjunction == ect)
		{
			CConstraintConjunction *pcconj =
				(CConstraintConjunction *) pcnstrChild;
			CUtils::AddRefAppend<CConstraint, CleanupRelease>(
				pdrgpcnstrNew, pcconj->Pdrgpcnstr());
		}
		else if (EctDisjunction == ectChild && EctDisjunction == ect)
		{
			CConstraintDisjunction *pcdisj =
				(CConstraintDisjunction *) pcnstrChild;
			CUtils::AddRefAppend<CConstraint, CleanupRelease>(
				pdrgpcnstrNew, pcdisj->Pdrgpcnstr());
		}
		else
		{
			pcnstrChild->AddRef();
			pdrgpcnstrNew->Append(pcnstrChild);
		}
	}

	pdrgpcnstr->Release();
	return PdrgpcnstrDeduplicate(mp, pdrgpcnstrNew, ect);
}

//---------------------------------------------------------------------------
//	@function:
//		CConstraint::PdrgpcnstrDeduplicate
//
//	@doc:
//		Simplify an array of constraints to be used as children for a conjunction
//		or disjunction. If there are two or more elements that reference only one
//		particular column, these constraints are combined into one
//
//---------------------------------------------------------------------------
CConstraintArray *
CConstraint::PdrgpcnstrDeduplicate(CMemoryPool *mp,
								   CConstraintArray *pdrgpcnstr,
								   EConstraintType ect) const
{
	CConstraintArray *pdrgpcnstrNew = GPOS_NEW(mp) CConstraintArray(mp);

	CAutoRef<CColRefSet> pcrsDeduped(GPOS_NEW(mp) CColRefSet(mp));
	CAutoRef<IColConstraintsMapper> arccm;

	const ULONG length = pdrgpcnstr->Size();

	pdrgpcnstr->AddRef();
	if (length >= 5)
	{
		arccm = GPOS_NEW(mp) CColConstraintsHashMapper(mp, pdrgpcnstr);
	}
	else
	{
		arccm = GPOS_NEW(mp) CColConstraintsArrayMapper(mp, pdrgpcnstr);
	}

	for (ULONG ul = 0; ul < length; ul++)
	{
		CConstraint *pcnstrChild = (*pdrgpcnstr)[ul];
		CColRefSet *pcrs = pcnstrChild->PcrsUsed();

		GPOS_ASSERT(0 != pcrs->Size());
		// we only simplify constraints that reference a single column, otherwise
		// we add constraint as is
		if (1 != pcrs->Size())
		{
			pcnstrChild->AddRef();
			pdrgpcnstrNew->Append(pcnstrChild);
			continue;
		}

		CColRef *colref = pcrs->PcrFirst();
		if (pcrsDeduped->FMember(colref))
		{
			// current constraint has already been combined with a previous one
			continue;
		}

		CConstraintArray *pdrgpcnstrCol = arccm->PdrgPcnstrLookup(colref);

		if (1 == pdrgpcnstrCol->Size())
		{
			// if there is only one such constraint, then no simplification
			// for this column
			pdrgpcnstrCol->Release();
			pcnstrChild->AddRef();
			pdrgpcnstrNew->Append(pcnstrChild);
			continue;
		}

		CExpression *pexpr = NULL;

		if (EctConjunction == ect)
		{
			pexpr = PexprScalarConjDisj(mp, pdrgpcnstrCol, true /*fConj*/);
		}
		else
		{
			GPOS_ASSERT(EctDisjunction == ect);
			pexpr = PexprScalarConjDisj(mp, pdrgpcnstrCol, false /*fConj*/);
		}
		pdrgpcnstrCol->Release();
		GPOS_ASSERT(NULL != pexpr);

		CConstraint *pcnstrNew = NULL;
		if (CUtils::FScalarConst(pexpr))
		{
			pcnstrNew = CConstraintInterval::PciIntervalFromScalarConst(
				mp, colref, pexpr);
		}
		else
		{
			pcnstrNew =
				CConstraintInterval::PcnstrFromSingleBaseColExpr(mp, pexpr);
		}

		if (NULL == pcnstrNew)
		{
			// We ran into a type conflict that prevents us from using this method to simplify the constraint.
			// Give up and return the un-flattened constraint.
			// Note that if we get here, that means that
			//   a) a single constraint
			//   b) in case of a conjunction expression, none of the constraints
			//   c) in case of a disjunction, at least one of the constraints
			// could not be converted.
			pcnstrChild->AddRef();
			pcnstrNew = pcnstrChild;
		}

		pexpr->Release();
		pdrgpcnstrNew->Append(pcnstrNew);
		pcrsDeduped->Include(colref);
	}

	pdrgpcnstr->Release();

	return pdrgpcnstrNew;
}

//---------------------------------------------------------------------------
//	@function:
//		CConstraint::Phmcolconstr
//
//	@doc:
//		Construct mapping between columns and arrays of constraints
//
//---------------------------------------------------------------------------
ColRefToConstraintArrayMap *
CConstraint::Phmcolconstr(CMemoryPool *mp, CColRefSet *pcrs,
						  CConstraintArray *pdrgpcnstr) const
{
	GPOS_ASSERT(NULL != m_pcrsUsed);

	ColRefToConstraintArrayMap *phmcolconstr =
		GPOS_NEW(mp) ColRefToConstraintArrayMap(mp);

	CColRefSetIter crsi(*pcrs);
	while (crsi.Advance())
	{
		CColRef *colref = crsi.Pcr();
		CConstraintArray *pdrgpcnstrCol =
			PdrgpcnstrOnColumn(mp, pdrgpcnstr, colref, false /*fExclusive*/);

#ifdef GPOS_DEBUG
		BOOL fres =
#endif	//GPOS_DEBUG
			phmcolconstr->Insert(colref, pdrgpcnstrCol);
		GPOS_ASSERT(fres);
	}

	return phmcolconstr;
}

//---------------------------------------------------------------------------
//	@function:
//		CConstraint::PcnstrConjDisjRemapForColumn
//
//	@doc:
//		Create a copy of a conjunction/disjunction constraint mapped to
//		the given target column.  Each child constraint in the input
//		array is individually remapped to the target column.
//
//---------------------------------------------------------------------------
CConstraint *
CConstraint::PcnstrConjDisjRemapForColumn(CMemoryPool *mp, CColRef *colref,
										  CConstraintArray *pdrgpcnstr,
										  BOOL fConj) const
{
	GPOS_ASSERT(NULL != colref);

	CConstraintArray *pdrgpcnstrNew = GPOS_NEW(mp) CConstraintArray(mp);

	const ULONG length = pdrgpcnstr->Size();
	for (ULONG ul = 0; ul < length; ul++)
	{
		CConstraint *pcnstrChild =
			(*pdrgpcnstr)[ul]->PcnstrRemapForColumn(mp, colref);
		GPOS_ASSERT(NULL != pcnstrChild);

		pdrgpcnstrNew->Append(pcnstrChild);
	}

	if (fConj)
	{
		return PcnstrConjunction(mp, pdrgpcnstrNew);
	}
	return PcnstrDisjunction(mp, pdrgpcnstrNew);
}

//---------------------------------------------------------------------------
//	@function:
//		CConstraint::Contains
//
//	@doc:
//		Does the current constraint contain the given one?
//
//---------------------------------------------------------------------------
BOOL
CConstraint::Contains(CConstraint *pcnstr)
{
	if (IsConstraintUnbounded())
	{
		return true;
	}

	if (NULL == pcnstr || pcnstr->IsConstraintUnbounded())
	{
		return false;
	}

	if (this == pcnstr)
	{
		// a constraint always contains itself
		return true;
	}

	// check if we have computed this containment query before
	BOOL *pfContains = m_phmcontain->Find(pcnstr);
	if (NULL != pfContains)
	{
		return *pfContains;
	}

	BOOL fContains = true;

	// for each column used by the current constraint, we have to make sure that
	// the constraint on this column contains the corresponding given constraint
	CColRefSetIter crsi(*m_pcrsUsed);
	while (fContains && crsi.Advance())
	{
		CColRef *colref = crsi.Pcr();
		CConstraint *pcnstrColThis = Pcnstr(m_mp, colref);
		GPOS_ASSERT(NULL != pcnstrColThis);
		CConstraint *pcnstrColOther = pcnstr->Pcnstr(m_mp, colref);

		// convert each of them to interval (if they are not already)
		CConstraintInterval *pciThis =
			CConstraintInterval::PciIntervalFromConstraint(m_mp, pcnstrColThis,
														   colref);
		CConstraintInterval *pciOther =
			CConstraintInterval::PciIntervalFromConstraint(m_mp, pcnstrColOther,
														   colref);

		fContains = pciThis->FContainsInterval(m_mp, pciOther);
		pciThis->Release();
		pciOther->Release();
		pcnstrColThis->Release();
		CRefCount::SafeRelease(pcnstrColOther);
	}

	// insert containment query into the local map
#ifdef GPOS_DEBUG
	BOOL fSuccess =
#endif	// GPOS_DEBUG
		m_phmcontain->Insert(pcnstr, PfVal(fContains));
	GPOS_ASSERT(fSuccess);

	return fContains;
}

//---------------------------------------------------------------------------
//	@function:
//		CConstraint::Equals
//
//	@doc:
//		Equality function
//
//---------------------------------------------------------------------------
BOOL
CConstraint::Equals(CConstraint *pcnstr)
{
	if (NULL == pcnstr || pcnstr->IsConstraintUnbounded())
	{
		return IsConstraintUnbounded();
	}

	// check for pointer equality first
	if (this == pcnstr)
	{
		return true;
	}

	return (this->Contains(pcnstr) && pcnstr->Contains(this));
}

//---------------------------------------------------------------------------
//	@function:
//		CConstraint::PrintConjunctionDisjunction
//
//	@doc:
//		Common functionality for printing conjunctions and disjunctions
//
//---------------------------------------------------------------------------
IOstream &
CConstraint::PrintConjunctionDisjunction(IOstream &os,
										 CConstraintArray *pdrgpcnstr) const
{
	EConstraintType ect = Ect();
	GPOS_ASSERT(EctConjunction == ect || EctDisjunction == ect);

	os << "(";
	const ULONG arity = pdrgpcnstr->Size();
	(*pdrgpcnstr)[0]->OsPrint(os);

	for (ULONG ul = 1; ul < arity; ul++)
	{
		if (EctConjunction == ect)
		{
			os << " AND ";
		}
		else
		{
			os << " OR ";
		}
		(*pdrgpcnstr)[ul]->OsPrint(os);
	}
	os << ")";

	return os;
}

BOOL
CConstraint::FNullCheckRedundant(CMemoryPool *mp, CConstraint *pcnstr,
								 CColRef *colref)
{
	GPOS_ASSERT(NULL != pcnstr);

	// For a base colref we intentionally do NOT inspect whether the
	// constraint is bounded before declaring the NULL check redundant.
	// The right gate would be to consult the NULL frequency for the
	// column and only strip the NULL check when that frequency is
	// insignificant, but plumbing stats through here is more surgery
	// than we want to take on right now. As a pragmatic stand-in we
	// strip the NULL check whenever any constraint exists on colref;
	// phantom-derived constraints are treated more conservatively below.
	CConstraint *pcnstrCol = pcnstr->Pcnstr(mp, colref);
	if (NULL != pcnstrCol)
	{
		pcnstrCol->Release();
		return true;
	}

	// Phantom-derived reasoning only applies when the feature is on.
	if (!GPOS_FTRACE(EopttraceExpressionConstraints))
	{
		return false;
	}

	CColumnFactory *pcf = COptCtxt::PoctxtFromTLS()->Pcf();
	const CColRefSet *pcrsPhantoms = pcf->PcrsPhantoms(colref);
	if (NULL == pcrsPhantoms)
	{
		return false;
	}

	// For phantom columns the NULL check is redundant when either:
	//   (a) the phantom carries a bounded interval constraint — any
	//       finite range inherently excludes NULL; or
	//   (b) the phantom involves a function call. Even without a
	//		 bounded constraint, paying to evaluate a function on
	//		 every scanned tuple just to run a NULL test is rarely
	//		 the right trade-off, so we declare the NULL check
	//		 redundant as well. We may expand the list of operators
	//		 to exclude going forward.
	COperator::EOperatorId op_ids[] = {COperator::EopScalarFunc};
	CColRefSetIter crsi(*pcrsPhantoms);
	while (crsi.Advance())
	{
		CColRef *pcrPhantom = crsi.Pcr();
		CConstraint *pcnstrPhantom = pcnstr->Pcnstr(mp, pcrPhantom);
		if (NULL != pcnstrPhantom)
		{
			BOOL fBounded =
				!pcnstrPhantom->IsConstraintUnbounded(false /*fNullIncluded*/);
			pcnstrPhantom->Release();
			if (fBounded)
			{
				return true;
			}
		}

		CExpression *pexprPhantom = pcf->PexprGet(pcrPhantom);
		if (NULL != pexprPhantom &&
			CUtils::FHasOp(pexprPhantom, op_ids, GPOS_ARRAY_SIZE(op_ids)))
		{
			return true;
		}
	}

	return false;
}

// EOF

//---------------------------------------------------------------------------
//	Greenplum Database
//	Copyright (C) 2012 EMC Corp.
//
//	@filename:
//		CPropConstraint.cpp
//
//	@doc:
//		Implementation of constraint property
//---------------------------------------------------------------------------

#include "gpopt/base/CPropConstraint.h"

#include "gpos/base.h"
#include "gpos/error/CAutoTrace.h"

#include "gpopt/base/CColRefSetIter.h"
#include "gpopt/base/CColumnFactory.h"
#include "gpopt/base/CConstraint.h"
#include "gpopt/base/CConstraintConjunction.h"
#include "gpopt/base/COptCtxt.h"
#include "gpopt/base/CUtils.h"
#include "gpopt/operators/CExpression.h"
#include "gpopt/operators/CPredicateUtils.h"

using namespace gpopt;

FORCE_GENERATE_DBGSTR(CPropConstraint);

//---------------------------------------------------------------------------
//	@function:
//		CPropConstraint::CPropConstraint
//
//	@doc:
//		Ctor
//
//---------------------------------------------------------------------------
CPropConstraint::CPropConstraint(CMemoryPool *mp, CColRefSetArray *pdrgpcrs,
								 CConstraint *pcnstr)
	: m_pdrgpcrs(pdrgpcrs), m_phmcrcrs(NULL), m_pcnstr(pcnstr)
{
	GPOS_ASSERT(NULL != pdrgpcrs);
	InitHashMap(mp);
}

//---------------------------------------------------------------------------
//	@function:
//		CPropConstraint::~CPropConstraint
//
//	@doc:
//		Dtor
//
//---------------------------------------------------------------------------
CPropConstraint::~CPropConstraint()
{
	m_pdrgpcrs->Release();
	CRefCount::SafeRelease(m_phmcrcrs);
	CRefCount::SafeRelease(m_pcnstr);
}

//---------------------------------------------------------------------------
//	@function:
//		CPropConstraint::InitHashMap
//
//	@doc:
//		Initialize mapping between columns and equivalence classes
//
//---------------------------------------------------------------------------
void
CPropConstraint::InitHashMap(CMemoryPool *mp)
{
	GPOS_ASSERT(NULL == m_phmcrcrs);
	const ULONG ulEquiv = m_pdrgpcrs->Size();

	// m_phmcrcrs is only needed when storing equivalent columns
	if (0 != ulEquiv)
	{
		m_phmcrcrs = GPOS_NEW(mp) ColRefToColRefSetMap(mp);
	}
	for (ULONG ul = 0; ul < ulEquiv; ul++)
	{
		CColRefSet *pcrs = (*m_pdrgpcrs)[ul];

		CColRefSetIter crsi(*pcrs);
		while (crsi.Advance())
		{
			pcrs->AddRef();
#ifdef GPOS_DEBUG
			BOOL fres =
#endif	//GPOS_DEBUG
				m_phmcrcrs->Insert(crsi.Pcr(), pcrs);
			GPOS_ASSERT(fres);
		}
	}
}

//---------------------------------------------------------------------------
//	@function:
//		CPropConstraint::FContradiction
//
//	@doc:
//		Is this a contradiction
//
//---------------------------------------------------------------------------
BOOL
CPropConstraint::FContradiction() const
{
	return (NULL != m_pcnstr && m_pcnstr->FContradiction());
}

//---------------------------------------------------------------------------
//	@function:
//		CPropConstraint::PexprScalarMappedFromEquivCols
//
//	@doc:
//		Return scalar expression on the given column mapped from all
//		constraints on its equivalent columns.  Equivalence classes and
//		constraints are gathered from up to three sources:
//		  1. this         – current operator level
//		  2. ppcOuterRefs – immediate outer query (for correlated
//		     subqueries)
//		  3. ppcSubquery  – nested correlated subquery (inner-to-outer
//		     inference)
//		Constraints from all sources are combined into a conjunction
//		and remapped to 'colref'.
//
//---------------------------------------------------------------------------
//
//	@function:
//		CPropConstraint::PcnstrFromSource
//
//	@doc:
//		Extract a direct constraint on colref from a given
//		CPropConstraint source.  Returns NULL if the source is
//		NULL or has no constraint on colref.
//
//---------------------------------------------------------------------------
CConstraint *
CPropConstraint::PcnstrFromSource(CMemoryPool *mp, const CColRef *colref,
								  CPropConstraint *ppc)
{
	if (NULL == ppc || NULL == ppc->m_pcnstr)
	{
		return NULL;
	}

	return ppc->m_pcnstr->Pcnstr(mp, colref);
}


//---------------------------------------------------------------------------
//
//	@function:
//		CPropConstraint::PcnstrFromAllSources
//
//	@doc:
//		Extract constraints on pcrsTarget from this object,
//		ppcOuterRefs, and ppcSubquery, returning a conjoined
//		CConstraint (or NULL).
//
//---------------------------------------------------------------------------
CConstraint *
CPropConstraint::PcnstrFromAllSources(CMemoryPool *mp, CColRefSet *pcrsTarget,
									  CPropConstraint *ppcOuterRefs,
									  CPropConstraint *ppcSubquery) const
{
	CConstraintArray *constraints = GPOS_NEW(mp) CConstraintArray(mp);

	if (NULL != m_pcnstr)
	{
		CConstraint *pcnstr = m_pcnstr->Pcnstr(mp, pcrsTarget);
		if (NULL != pcnstr)
		{
			constraints->Append(pcnstr);
		}
	}

	if (NULL != ppcOuterRefs && NULL != ppcOuterRefs->m_pcnstr)
	{
		CConstraint *pcnstr = ppcOuterRefs->m_pcnstr->Pcnstr(mp, pcrsTarget);
		if (NULL != pcnstr)
		{
			constraints->Append(pcnstr);
		}
	}

	if (NULL != ppcSubquery && NULL != ppcSubquery->m_pcnstr)
	{
		CConstraint *pcnstr = ppcSubquery->m_pcnstr->Pcnstr(mp, pcrsTarget);
		if (NULL != pcnstr)
		{
			constraints->Append(pcnstr);
		}
	}

	return CConstraint::PcnstrConjunction(mp, constraints);
}

//---------------------------------------------------------------------------
CExpression *
CPropConstraint::PexprScalarMappedFromEquivCols(
	CMemoryPool *mp, CColRef *colref, CPropConstraint *ppcOuterRefs,
	CPropConstraint *ppcSubquery) const
{
	// Collect equivalence classes from all three sources
	CColRefSet *pcrsLocal =
		(NULL != m_phmcrcrs) ? m_phmcrcrs->Find(colref) : NULL;

	CColRefSet *pcrsOuter = NULL;
	if (NULL != ppcOuterRefs && NULL != ppcOuterRefs->m_phmcrcrs)
	{
		pcrsOuter = ppcOuterRefs->m_phmcrcrs->Find(colref);
	}

	CColRefSet *pcrsSubq = NULL;
	if (NULL != ppcSubquery && NULL != ppcSubquery->m_phmcrcrs)
	{
		pcrsSubq = ppcSubquery->m_phmcrcrs->Find(colref);
	}

	// For local and outer sources, we need at least one *other*
	// equiv member to infer from.  For the subquery source, a
	// singleton equiv class containing only colref is sufficient:
	// the subquery derivation already scoped constraints to outer
	// refs, so colref's own constraint is directly extractable.
	if ((NULL == pcrsLocal || 1 >= pcrsLocal->Size()) &&
		(NULL == pcrsOuter || 1 >= pcrsOuter->Size()) &&
		(NULL == pcrsSubq || 1 > pcrsSubq->Size()))
	{
		return NULL;
	}

	// Build the union of all equivalent columns, excluding colref
	CColRefSet *pcrsEquiv = GPOS_NEW(mp) CColRefSet(mp);
	if (NULL != pcrsLocal)
	{
		pcrsEquiv->Include(pcrsLocal);
	}
	if (NULL != pcrsOuter)
	{
		pcrsEquiv->Include(pcrsOuter);
	}
	if (NULL != pcrsSubq)
	{
		pcrsEquiv->Include(pcrsSubq);
	}
	pcrsEquiv->Exclude(colref);

	CConstraintArray *constraints = GPOS_NEW(mp) CConstraintArray(mp);

	CConstraint *pcnstrEquiv =
		PcnstrFromAllSources(mp, pcrsEquiv, ppcOuterRefs, ppcSubquery);
	if (NULL != pcnstrEquiv)
	{
		constraints->Append(pcnstrEquiv);
	}

	CConstraint *pcnstrSubq = PcnstrFromSource(mp, colref, ppcSubquery);
	if (NULL != pcnstrSubq)
	{
		constraints->Append(pcnstrSubq);
	}

	CConstraint *pcnstr = CConstraint::PcnstrConjunction(mp, constraints);

	// Derive the inferred expression from equiv members' own
	// constraints.  If bounded, return it directly.  If the range
	// is (-inf, inf) regardless of null status (e.g. NOT NULL
	// only), hold onto it and proceed to the phantom lookup,
	// which may yield tighter bounds to conjoin with.
	CExpression *pexprFromEquiv = NULL;
	if (NULL != pcnstr)
	{
		BOOL fUnbounded =
			pcnstr->IsConstraintUnbounded(false /*fNullIncluded*/);
		CConstraint *pcnstrCol = pcnstr->PcnstrRemapForColumn(mp, colref);
		pexprFromEquiv = pcnstrCol->PexprScalarManifested(mp);
		pexprFromEquiv->AddRef();
		pcnstr->Release();
		pcnstrCol->Release();

		if (!fUnbounded)
		{
			pcrsEquiv->Release();
			return pexprFromEquiv;
		}
	}

	// Collect the phantoms of the non-phantom equiv members
	// and extract constraints on those phantoms.
	CColumnFactory *pcf = COptCtxt::PoctxtFromTLS()->Pcf();
	CColRefSet *pcrsPhantoms = GPOS_NEW(mp) CColRefSet(mp);
	CColRefSetIter crsiEquiv(*pcrsEquiv);
	while (crsiEquiv.Advance())
	{
		CColRef *pcrMember = crsiEquiv.Pcr();
		if (CColRef::EcrtPhantom == pcrMember->Ecrt())
		{
			continue;
		}
		const CColRefSet *pcrsAssoc = pcf->PcrsPhantoms(pcrMember);
		if (NULL != pcrsAssoc)
		{
			pcrsPhantoms->Include(pcrsAssoc);
		}
	}

	if (0 == pcrsPhantoms->Size())
	{
		pcrsPhantoms->Release();
		pcrsEquiv->Release();
		return pexprFromEquiv;
	}

	CConstraint *pcnstrPhantom =
		PcnstrFromAllSources(mp, pcrsPhantoms, ppcOuterRefs, ppcSubquery);
	pcrsPhantoms->Release();

	// If the phantom constraint is NULL or unbounded, it adds no
	// value beyond what pexprFromEquiv already provides (e.g., NOT NULL).
	if (NULL == pcnstrPhantom ||
		pcnstrPhantom->IsConstraintUnbounded(false /*fNullIncluded*/))
	{
		CRefCount::SafeRelease(pcnstrPhantom);
		pcrsEquiv->Release();
		return pexprFromEquiv;
	}

	// Manifest phantom colrefs into their defining expressions
	// (e.g., phantom_b → b+1)
	CExpression *pexprManifested = pcnstrPhantom->PexprScalarManifested(mp);
	pexprManifested->AddRef();
	pcnstrPhantom->Release();

	// Remap all non-phantom equiv members to colref
	UlongToColRefMap *colref_mapping = GPOS_NEW(mp) UlongToColRefMap(mp);
	CColRefSetIter crsiRemap(*pcrsEquiv);
	while (crsiRemap.Advance())
	{
		CColRef *pcrMember = crsiRemap.Pcr();
		if (CColRef::EcrtPhantom == pcrMember->Ecrt())
		{
			continue;
		}
		colref_mapping->Insert(GPOS_NEW(mp) ULONG(pcrMember->Id()), colref);
	}

	pcrsEquiv->Release();
	CExpression *pexprRemapped = pexprManifested->PexprCopyWithRemappedColumns(
		mp, colref_mapping, false /*must_exist*/);
	pexprManifested->Release();
	colref_mapping->Release();

	// If the target colref itself is a phantom, manifest once more
	CExpression *pexprPhantomResult =
		CConstraint::PexprManifestPhantoms(mp, pexprRemapped, pcf);
	pexprRemapped->Release();

	// Bounded phantom result subsumes pexprFromEquiv
	CRefCount::SafeRelease(pexprFromEquiv);

	return pexprPhantomResult;
}

CExpression *
CPropConstraint::PexprScalarMappedFromPhantomEquivCols(
	CMemoryPool *mp, CColRef *colref, CPropConstraint *ppcOuterRefs,
	CPropConstraint *ppcSubquery) const
{
	// First try the base column's own equivalence class.
	CExpression *pexprBase =
		PexprScalarMappedFromEquivCols(mp, colref, ppcOuterRefs, ppcSubquery);
	if (NULL != pexprBase)
	{
		return pexprBase;
	}

	// Look up phantom colrefs associated with this base column.
	CColumnFactory *pcf = COptCtxt::PoctxtFromTLS()->Pcf();
	const CColRefSet *pcrsPhantoms = pcf->PcrsPhantoms(colref);
	if (NULL == pcrsPhantoms || 0 == pcrsPhantoms->Size())
	{
		return NULL;
	}

	// For each phantom, try to infer a predicate from its
	// equivalence class.  PexprScalarMappedFromEquivCols already
	// manifests phantoms in its output, so each result is in
	// terms of the original expressions.
	CExpressionArray *results = GPOS_NEW(mp) CExpressionArray(mp);
	CColRefSetIter crsi(*pcrsPhantoms);
	while (crsi.Advance())
	{
		CColRef *pcrPhantom = crsi.Pcr();
		CExpression *pexprInferred = PexprScalarMappedFromEquivCols(
			mp, pcrPhantom, ppcOuterRefs, ppcSubquery);
		if (NULL != pexprInferred)
		{
			results->Append(pexprInferred);
		}
	}

	if (0 == results->Size())
	{
		results->Release();
		return NULL;
	}

	return CPredicateUtils::PexprConjunction(mp, results);
}

//---------------------------------------------------------------------------
//	@function:
//		CPropConstraint::OsPrint
//
//	@doc:
//		debug print
//
//---------------------------------------------------------------------------
IOstream &
CPropConstraint::OsPrint(IOstream &os) const
{
	const ULONG length = m_pdrgpcrs->Size();
	if (0 < length)
	{
		os << "Equivalence Classes: { ";

		for (ULONG ul = 0; ul < length; ul++)
		{
			CColRefSet *pcrs = (*m_pdrgpcrs)[ul];
			os << "(" << *pcrs << ") ";
		}

		os << "} ";
	}

	if (NULL != m_pcnstr)
	{
		os << "Constraint:" << *m_pcnstr;
	}

	return os;
}

// EOF

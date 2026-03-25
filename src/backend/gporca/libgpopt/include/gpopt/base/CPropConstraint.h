//---------------------------------------------------------------------------
//	Greenplum Database
//	Copyright (C) 2012 EMC Corp.
//
//	@filename:
//		CPropConstraint.h
//
//	@doc:
//		Representation of constraint property
//---------------------------------------------------------------------------
#ifndef GPOPT_CPropConstraint_H
#define GPOPT_CPropConstraint_H

#include "gpos/base.h"
#include "gpos/common/CRefCount.h"

#include "gpopt/base/CColRefSet.h"
#include "gpopt/base/CConstraint.h"

namespace gpopt
{
using namespace gpos;

// forward declaration
class CConstraint;
class CExpression;

//---------------------------------------------------------------------------
//	@class:
//		CPropConstraint
//
//	@doc:
//		Representation of constraint property
//
//---------------------------------------------------------------------------
class CPropConstraint : public CRefCount, public DbgPrintMixin<CPropConstraint>
{
private:
	// array of equivalence classes
	CColRefSetArray *m_pdrgpcrs;

	// mapping from column to equivalence class
	ColRefToColRefSetMap *m_phmcrcrs;

	// constraint
	CConstraint *m_pcnstr;

	// hidden copy ctor
	CPropConstraint(const CPropConstraint &);

	// initialize mapping from columns to equivalence classes
	void InitHashMap(CMemoryPool *mp);

	// Extract a direct constraint on colref from a given source.
	static CConstraint *PcnstrFromSource(CMemoryPool *mp, const CColRef *colref,
										 CPropConstraint *ppc);

	// Extract constraints on pcrsTarget from this, ppcOuterRefs,
	// and ppcSubquery, returning a conjoined constraint (or NULL).
	CConstraint *PcnstrFromAllSources(CMemoryPool *mp, CColRefSet *pcrsTarget,
									  CPropConstraint *ppcOuterRefs,
									  CPropConstraint *ppcSubquery) const;

public:
	// ctor
	CPropConstraint(CMemoryPool *mp, CColRefSetArray *pdrgpcrs,
					CConstraint *pcnstr);

	// dtor
	virtual ~CPropConstraint();

	// equivalence classes
	CColRefSetArray *
	PdrgpcrsEquivClasses() const
	{
		return m_pdrgpcrs;
	}

	// mapping
	CColRefSet *
	PcrsEquivClass(const CColRef *colref) const
	{
		if (NULL == m_phmcrcrs)
		{
			return NULL;
		}
		return m_phmcrcrs->Find(colref);
	}

	// constraint
	CConstraint *
	Pcnstr() const
	{
		return m_pcnstr;
	}

	// is this a contradiction
	BOOL FContradiction() const;

	// scalar expression on given column mapped from all constraints
	// on its equivalent columns, considering equivalence classes from
	// three sources: this (current level), ppcOuterRefs (immediate
	// outer query), and ppcSubquery (nested correlated subquery)
	CExpression *PexprScalarMappedFromEquivCols(
		CMemoryPool *mp, CColRef *colref, CPropConstraint *ppcOuterRefs,
		CPropConstraint *ppcSubquery) const;

	// Infer predicates for a given column from both its own and
	// its associated phantom expressions' equivalence classes
	CExpression *PexprScalarMappedFromPhantomEquivCols(
		CMemoryPool *mp, CColRef *colref, CPropConstraint *ppcOuterRefs,
		CPropConstraint *ppcSubquery) const;

	// print
	virtual IOstream &OsPrint(IOstream &os) const;

};	// class CPropConstraint

// shorthand for printing
inline IOstream &
operator<<(IOstream &os, CPropConstraint &pc)
{
	return pc.OsPrint(os);
}
}  // namespace gpopt

#endif	// !GPOPT_CPropConstraint_H

// EOF

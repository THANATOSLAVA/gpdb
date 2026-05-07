//---------------------------------------------------------------------------
//	Greenplum Database
//	Copyright (C) 2008, 2009 Greenplum, Inc.
//
//	@filename:
//		CColumnFactory.cpp
//
//	@doc:
//		Implementation of column reference management
//---------------------------------------------------------------------------

#include "gpopt/base/CColumnFactory.h"

#include "gpos/base.h"
#include "gpos/common/CAutoP.h"
#include "gpos/common/CSyncHashtableAccessByKey.h"
#include "gpos/memory/CAutoMemoryPool.h"
#include "gpos/string/CWStringDynamic.h"

#include "gpopt/base/CColRefComputed.h"
#include "gpopt/base/CColRefPhantom.h"
#include "gpopt/base/CColRefTable.h"
#include "gpopt/operators/CExpression.h"
#include "gpopt/operators/CScalar.h"
#include "gpopt/operators/CScalarIdent.h"
#include "gpopt/operators/CScalarProjectElement.h"
#include "naucrates/md/CMDIdGPDB.h"
#include "naucrates/traceflags/traceflags.h"

using namespace gpopt;
using namespace gpmd;

#define GPOPT_COLFACTORY_HT_BUCKETS 9999

//---------------------------------------------------------------------------
//	@function:
//		CColumnFactory::CColumnFactory
//
//	@doc:
//		ctor
//
//---------------------------------------------------------------------------
CColumnFactory::CColumnFactory()
	: m_mp(NULL),
	  m_computed2dependencies(NULL),
	  m_expr2phantom(NULL),
	  m_phantom2expr(NULL),
	  m_colref2phantoms(NULL),
	  m_aul(0)
{
	CAutoMemoryPool amp;
	m_mp = amp.Pmp();

	// initialize hash table
	m_sht.Init(m_mp, GPOPT_COLFACTORY_HT_BUCKETS, GPOS_OFFSET(CColRef, m_link),
			   GPOS_OFFSET(CColRef, m_id), &(CColRef::m_ulInvalid),
			   CColRef::HashValue, CColRef::Equals);

	// now it's safe to detach the auto pool
	(void) amp.Detach();
}


//---------------------------------------------------------------------------
//	@function:
//		CColumnFactory::~CColumnFactory
//
//	@doc:
//		dtor
//
//---------------------------------------------------------------------------
CColumnFactory::~CColumnFactory()
{
	CRefCount::SafeRelease(m_computed2dependencies);
	CRefCount::SafeRelease(m_expr2phantom);
	CRefCount::SafeRelease(m_phantom2expr);
	CRefCount::SafeRelease(m_colref2phantoms);

	// dealloc hash table
	m_sht.Cleanup();

	// destroy mem pool
	CMemoryPoolManager *pmpm = CMemoryPoolManager::GetMemoryPoolMgr();
	pmpm->Destroy(m_mp);
}

//---------------------------------------------------------------------------
//	@function:
//		CColumnFactory::Initialize
//
//	@doc:
//		Initialize the hash map between computed column and used columns
//
//---------------------------------------------------------------------------
void
CColumnFactory::Initialize()
{
	m_computed2dependencies = GPOS_NEW(m_mp) ColRefToColRefSetMap(m_mp);

	// Phantom-column maps are only needed when the feature is enabled.
	// Leaving them NULL when the GUC is off means PcrGet can use their
	// absence as a fast indicator that phantom creation is disabled,
	// without needing to consult the trace flag at every call site.
	if (GPOS_FTRACE(EopttraceExpressionConstraints))
	{
		m_expr2phantom = GPOS_NEW(m_mp) ExprToColRefMap(m_mp);
		m_phantom2expr = GPOS_NEW(m_mp) ColRefToExprMap(m_mp);
		m_colref2phantoms = GPOS_NEW(m_mp) ColRefToColRefSetMap(m_mp);
	}
}

//---------------------------------------------------------------------------
//	@function:
//		CColumnFactory::PcrCreate
//
//	@doc:
//		Variant without name for computed columns
//
//---------------------------------------------------------------------------
CColRef *
CColumnFactory::PcrCreate(const IMDType *pmdtype, INT type_modifier,
						  CColRef::Ecolreftype ecrt)
{
	// increment atomic counter
	ULONG id = m_aul++;

	WCHAR wszFmt[] = GPOS_WSZ_LIT("ColRef_%04d");
	CWStringDynamic *pstrTempName = GPOS_NEW(m_mp) CWStringDynamic(m_mp);
	CAutoP<CWStringDynamic> a_pstrTempName(pstrTempName);
	pstrTempName->AppendFormat(wszFmt, id);
	CWStringConst strName(pstrTempName->GetBuffer());
	return PcrCreate(pmdtype, type_modifier, id, CName(&strName), ecrt);
}


//---------------------------------------------------------------------------
//	@function:
//		CColumnFactory::PcrCreate
//
//	@doc:
//		Variant without name for computed columns
//
//---------------------------------------------------------------------------
CColRef *
CColumnFactory::PcrCreate(const IMDType *pmdtype, INT type_modifier,
						  const CName &name)
{
	ULONG id = m_aul++;

	return PcrCreate(pmdtype, type_modifier, id, name, CColRef::EcrtComputed);
}


//---------------------------------------------------------------------------
//	@function:
//		CColumnFactory::PcrCreate
//
//	@doc:
//		Basic implementation of all factory methods;
//		Name and id have already determined, we just create the ColRef and
//		insert it into the hashtable
//
//---------------------------------------------------------------------------
CColRef *
CColumnFactory::PcrCreate(const IMDType *pmdtype, INT type_modifier, ULONG id,
						  const CName &name, CColRef::Ecolreftype ecrt)
{
	CName *pnameCopy = GPOS_NEW(m_mp) CName(m_mp, name);
	CAutoP<CName> a_pnameCopy(pnameCopy);

	CColRef *colref = NULL;
	if (CColRef::EcrtComputed == ecrt)
	{
		colref = GPOS_NEW(m_mp)
			CColRefComputed(pmdtype, type_modifier, id, pnameCopy);
	}
	else
	{
		GPOS_ASSERT(CColRef::EcrtPhantom == ecrt);
		colref = GPOS_NEW(m_mp)
			CColRefPhantom(pmdtype, type_modifier, id, pnameCopy);
	}

	(void) a_pnameCopy.Reset();
	CAutoP<CColRef> a_pcr(colref);

	// ensure uniqueness
	GPOS_ASSERT(NULL == LookupColRef(id));
	m_sht.Insert(colref);
	colref->MarkAsUsed();

	return a_pcr.Reset();
}


//---------------------------------------------------------------------------
//	@function:
//		CColumnFactory::PcrCreate
//
//	@doc:
//		Basic implementation of all factory methods;
//		Name and id have already determined, we just create the ColRef and
//		insert it into the hashtable
//
//---------------------------------------------------------------------------
CColRef *
CColumnFactory::PcrCreate(const CColumnDescriptor *pcoldesc, ULONG id,
						  const CName &name, ULONG ulOpSource,
						  BOOL mark_as_used, IMDId *mdid_table)
{
	CName *pnameCopy = GPOS_NEW(m_mp) CName(m_mp, name);
	CAutoP<CName> a_pnameCopy(pnameCopy);

	CColRef *colref =
		GPOS_NEW(m_mp) CColRefTable(pcoldesc, id, pnameCopy, ulOpSource);
	(void) a_pnameCopy.Reset();
	CAutoP<CColRef> a_pcr(colref);

	// ensure uniqueness
	GPOS_ASSERT(NULL == LookupColRef(id));
	m_sht.Insert(colref);
	if (mark_as_used)
	{
		colref->MarkAsUsed();
	}
	if (mdid_table)
	{
		colref->SetMdidTable(mdid_table);
	}

	return a_pcr.Reset();
}


//---------------------------------------------------------------------------
//	@function:
//		CColumnFactory::PcrCreate
//
//	@doc:
//		Basic implementation of all factory methods;
//		Name and id have already determined, we just create the ColRef and
//		insert it into the hashtable
//
//---------------------------------------------------------------------------
CColRef *
CColumnFactory::PcrCreate(const IMDType *pmdtype, INT type_modifier,
						  IMDId *mdid_table, INT attno, BOOL is_nullable,
						  ULONG id, const CName &name, ULONG ulOpSource,
						  BOOL isDistCol, ULONG ulWidth)
{
	CName *pnameCopy = GPOS_NEW(m_mp) CName(m_mp, name);
	CAutoP<CName> a_pnameCopy(pnameCopy);

	CColRef *colref = GPOS_NEW(m_mp)
		CColRefTable(pmdtype, type_modifier, attno, is_nullable, id, pnameCopy,
					 ulOpSource, isDistCol, ulWidth);
	(void) a_pnameCopy.Reset();
	CAutoP<CColRef> a_pcr(colref);

	// ensure uniqueness
	GPOS_ASSERT(NULL == LookupColRef(id));
	m_sht.Insert(colref);
	colref->MarkAsUsed();
	colref->SetMdidTable(mdid_table);

	return a_pcr.Reset();
}

//---------------------------------------------------------------------------
//	@function:
//		CColumnFactory::PcrCreate
//
//	@doc:
//		Variant with alias/name for base table columns
//
//---------------------------------------------------------------------------
CColRef *
CColumnFactory::PcrCreate(const CColumnDescriptor *pcoldesc, const CName &name,
						  ULONG ulOpSource, BOOL mark_as_used,
						  IMDId *mdid_table)
{
	ULONG id = m_aul++;

	return PcrCreate(pcoldesc, id, name, ulOpSource, mark_as_used, mdid_table);
}

//---------------------------------------------------------------------------
//	@function:
//		CColumnFactory::PcrCopy
//
//	@doc:
//		Create a copy of the given colref
//
//---------------------------------------------------------------------------
CColRef *
CColumnFactory::PcrCopy(const CColRef *colref)
{
	CName name(colref->Name());
	if (CColRef::EcrtComputed == colref->Ecrt())
	{
		return PcrCreate(colref->RetrieveType(), colref->TypeModifier(), name);
	}

	GPOS_ASSERT(CColRef::EcrtTable == colref->Ecrt());
	ULONG id = m_aul++;
	CColRefTable *pcrTable =
		CColRefTable::PcrConvert(const_cast<CColRef *>(colref));

	return PcrCreate(colref->RetrieveType(), colref->TypeModifier(),
					 colref->GetMdidTable(), pcrTable->AttrNum(),
					 pcrTable->IsNullable(), id, name, pcrTable->UlSourceOpId(),
					 colref->IsDistCol(), pcrTable->Width());
}

//---------------------------------------------------------------------------
//	@function:
//		CColumnFactory::LookupColRef
//
//	@doc:
//		Lookup by id
//
//---------------------------------------------------------------------------
CColRef *
CColumnFactory::LookupColRef(ULONG id)
{
	CSyncHashtableAccessByKey<CColRef, ULONG> shtacc(m_sht, id);

	CColRef *colref = shtacc.Find();

	return colref;
}


//---------------------------------------------------------------------------
//	@function:
//		CColumnFactory::Destroy
//
//	@doc:
//		unlink and destruct
//
//---------------------------------------------------------------------------
void
CColumnFactory::Destroy(CColRef *colref)
{
	GPOS_ASSERT(NULL != colref);

	ULONG id = colref->m_id;

	{
		// scope for the hash table accessor
		CSyncHashtableAccessByKey<CColRef, ULONG> shtacc(m_sht, id);

		CColRef *pcrFound = shtacc.Find();
		GPOS_ASSERT(colref == pcrFound);

		// unlink from hashtable
		shtacc.Remove(pcrFound);
	}

	GPOS_DELETE(colref);
}


//---------------------------------------------------------------------------
//	@function:
//		CColumnFactory::PcrsUsedInComputedCol
//
//	@doc:
//		Lookup the set of used column references (if any) based on id of
//		computed column
//---------------------------------------------------------------------------
const CColRefSet *
CColumnFactory::PcrsUsedInComputedCol(const CColRef *colref)
{
	GPOS_ASSERT(NULL != colref);
	GPOS_ASSERT(NULL != m_computed2dependencies);

	// get its column reference set from the hash map
	const CColRefSet *pcrs = m_computed2dependencies->Find(colref);

	return pcrs;
}


//---------------------------------------------------------------------------
//	@function:
//		CColumnFactory::PcrGet
//
//	@doc:
//		Get or create a phantom column reference for the given scalar expression
//
//---------------------------------------------------------------------------
CColRef *
CColumnFactory::PcrGet(CExpression *pexprScalar, CColRef *pcr,
					   CMDAccessor *md_accessor)
{
	GPOS_ASSERT(NULL != pexprScalar);
	GPOS_ASSERT(NULL != md_accessor);

	// Both maps must be initialized for phantom creation to work.
	// If either is NULL the feature is disabled (GUC off); return NULL
	// so the caller treats this expression as non-constrainable.
	if (NULL == m_expr2phantom || NULL == m_phantom2expr)
	{
		return NULL;
	}

	// if the expression already has a phantom, return it directly
	CColRef *colref = m_expr2phantom->Find(pexprScalar);
	if (NULL != colref)
	{
		return colref;
	}

	// create a new phantom column reference
	CScalar *popScalar = CScalar::PopConvert(pexprScalar->Pop());
	const IMDType *pmdtype = md_accessor->RetrieveType(popScalar->MdidType());
	colref =
		PcrCreate(pmdtype, popScalar->TypeModifier(), CColRef::EcrtPhantom);

	// add to maps
	pexprScalar->AddRef();
	BOOL fInserted GPOS_ASSERTS_ONLY =
		m_expr2phantom->Insert(pexprScalar, colref);
	GPOS_ASSERT(fInserted);

	fInserted = m_phantom2expr->Insert(colref, pexprScalar);
	GPOS_ASSERT(fInserted);

	MapPhantomColDependency(pcr, colref);

	return colref;
}

//---------------------------------------------------------------------------
//	@function:
//		CColumnFactory::MapPhantomColDependency
//
//	@doc:
//		Add mapping between table/computed and phantom column
//		Dependency: phantom -> base/computed
//		Map direction: keyed by base/computed column for fast
//		lookup of phantoms associated with this base column.
//
//---------------------------------------------------------------------------
void
CColumnFactory::MapPhantomColDependency(CColRef *pcr, CColRef *pcrPhantom)
{
	GPOS_ASSERT(NULL != pcr);
	GPOS_ASSERT(NULL != pcrPhantom);
	GPOS_ASSERT(NULL != m_colref2phantoms);

	CColRefSet *pcrsPhantoms = m_colref2phantoms->Find(pcr);
	if (NULL == pcrsPhantoms)
	{
		pcrsPhantoms = GPOS_NEW(m_mp) CColRefSet(m_mp);
		BOOL fInserted GPOS_ASSERTS_ONLY =
			m_colref2phantoms->Insert(pcr, pcrsPhantoms);
		GPOS_ASSERT(fInserted);
	}
	pcrsPhantoms->Include(pcrPhantom);
}

//---------------------------------------------------------------------------
//	@function:
//		CColumnFactory::PcrsPhantoms
//
//	@doc:
//		Return all phantom columns associated with the given column
//
//---------------------------------------------------------------------------
const CColRefSet *
CColumnFactory::PcrsPhantoms(const CColRef *colref) const
{
	GPOS_ASSERT(NULL != colref);

	if (NULL == m_colref2phantoms)
	{
		return NULL;
	}

	return m_colref2phantoms->Find(colref);
}

//---------------------------------------------------------------------------
//	@function:
//		CColumnFactory::PexprGet
//
//	@doc:
//		Lookup the scalar expression for the given phantom column reference
//
//---------------------------------------------------------------------------
CExpression *
CColumnFactory::PexprGet(const CColRef *colref)
{
	GPOS_ASSERT(NULL != colref);
	GPOS_ASSERT(CColRef::EcrtPhantom == colref->Ecrt());
	GPOS_ASSERT(NULL != m_phantom2expr);

	return m_phantom2expr->Find(colref);
}

//---------------------------------------------------------------------------
//	@function:
//		CColumnFactory::MapComputedColDependency
//
//	@doc:
//		Add mapping between computed column and table column
//		Dependency direction: computed -> table
//		Map direction: keyed by computed column for fast
//		lookup of table columns this computed column depends on.
//
//---------------------------------------------------------------------------
void
CColumnFactory::MapComputedColDependency(CExpression *pexpr)
{
	GPOS_ASSERT(NULL != pexpr);
	GPOS_ASSERT(NULL != m_computed2dependencies);

	const CScalarProjectElement *popScPrEl =
		CScalarProjectElement::PopConvert(pexpr->Pop());
	CColRef *pcrComputedCol = popScPrEl->Pcr();

	CColRefSet *pcrsUsed = pexpr->DeriveUsedColumns();
	if (NULL != pcrsUsed && 0 < pcrsUsed->Size())
	{
#ifdef GPOS_DEBUG
		BOOL fres =
#endif	// GPOS_DEBUG
			m_computed2dependencies->Insert(
				pcrComputedCol, GPOS_NEW(m_mp) CColRefSet(m_mp, *pcrsUsed));
		GPOS_ASSERT(fres);
	}
}


// EOF

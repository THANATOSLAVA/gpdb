//---------------------------------------------------------------------------
//	Greenplum Database
//	Copyright (C) 2026 Broadcom
//
//	@filename:
//		CColRefPhantom.h
//
//	@doc:
//		Column reference implementation for phantom columns
//---------------------------------------------------------------------------
#ifndef GPOS_CColRefPhantom_H
#define GPOS_CColRefPhantom_H

#include "gpos/base.h"

#include "gpopt/base/CColRef.h"
#include "gpopt/metadata/CName.h"
#include "naucrates/md/IMDType.h"

namespace gpopt
{
using namespace gpos;
using namespace gpmd;

//---------------------------------------------------------------------------
//	@class:
//		CColRefPhantom
//
//	@doc:
//
//---------------------------------------------------------------------------
class CColRefPhantom : public CColRef
{
private:
	// private copy ctor
	CColRefPhantom(const CColRefPhantom &);

public:
	// ctor
	CColRefPhantom(const IMDType *pmdtype, INT type_modifier, ULONG id,
				   const CName *pname);

	// dtor
	virtual ~CColRefPhantom();

	virtual CColRef::Ecolreftype
	Ecrt() const
	{
		return CColRef::EcrtPhantom;
	}

	// is column a system column?
	BOOL
	IsSystemCol() const
	{
		// we cannot introduce system columns as phantom column
		return false;
	}

	// is column a distribution column?
	BOOL
	IsDistCol() const
	{
		// we cannot introduce distribution columns as phantom column
		return false;
	};

};	// class CColRefPhantom

}  // namespace gpopt

#endif	// !GPOS_CColRefPhantom_H

// EOF

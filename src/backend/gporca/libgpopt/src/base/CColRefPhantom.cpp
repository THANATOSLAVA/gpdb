//---------------------------------------------------------------------------
//	Greenplum Database
//	Copyright (C) 2026 Broadcom
//
//	@filename:
//		CColRefPhantom.cpp
//
//	@doc:
//		Implementation of phantom column reference class
//---------------------------------------------------------------------------

#include "gpopt/base/CColRefPhantom.h"

#include "gpos/base.h"

using namespace gpopt;

//---------------------------------------------------------------------------
//	@function:
//		CColRefPhantom::CColRefPhantom
//
//	@doc:
//		Ctor
//
//---------------------------------------------------------------------------
CColRefPhantom::CColRefPhantom(const IMDType *pmdtype, INT type_modifier,
							   ULONG id, const CName *pname)
	: CColRef(pmdtype, type_modifier, id, pname)
{
}

//---------------------------------------------------------------------------
//	@function:
//		CColRefPhantom::~CColRefPhantom
//
//	@doc:
//		Dtor
//
//---------------------------------------------------------------------------
CColRefPhantom::~CColRefPhantom()
{
}

// EOF

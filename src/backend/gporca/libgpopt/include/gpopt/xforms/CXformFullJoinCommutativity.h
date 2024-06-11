//---------------------------------------------------------------------------
//	Greenplum Database
//	Copyright (C) 2024 VMware by Broadcom
//
//	@filename:
//		CXformFullJoinCommutativity.h
//
//	@doc:
//		Transform full join by commutativity
//---------------------------------------------------------------------------
#ifndef GPOPT_CXformFullJoinCommutativity_H
#define GPOPT_CXformFullJoinCommutativity_H

#include "gpos/base.h"

#include "gpopt/xforms/CXformExploration.h"

namespace gpopt
{
using namespace gpos;

//---------------------------------------------------------------------------
//	@class:
//		CXformFullJoinCommutativity
//
//	@doc:
//		Commutative transformation of join
//
//---------------------------------------------------------------------------
class CXformFullJoinCommutativity : public CXformExploration
{
private:
	// private copy ctor
	CXformFullJoinCommutativity(const CXformFullJoinCommutativity &);

public:
	// ctor
	explicit CXformFullJoinCommutativity(CMemoryPool *mp);

	// dtor
	virtual ~CXformFullJoinCommutativity()
	{
	}

	// ident accessors
	virtual EXformId
	Exfid() const
	{
		return ExfFullJoinCommutativity;
	}

	// return a string for xform name
	virtual const CHAR *
	SzId() const
	{
		return "CXformFullJoinCommutativity";
	}

	// compatibility function
	BOOL FCompatible(CXform::EXformId exfid);

	// compute xform promise for a given expression handle
	virtual EXformPromise
	Exfp(CExpressionHandle &  // exprhdl
	) const
	{
		return CXform::ExfpHigh;
	}

	// actual transform
	void Transform(CXformContext *pxfctxt, CXformResult *pxfres,
				   CExpression *pexpr) const;

};	// class CXformFullJoinCommutativity

}  // namespace gpopt


#endif	// !GPOPT_CXformFullJoinCommutativity_H

// EOF

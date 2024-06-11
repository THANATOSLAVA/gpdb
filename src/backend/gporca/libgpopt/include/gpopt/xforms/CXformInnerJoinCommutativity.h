//---------------------------------------------------------------------------
//	Greenplum Database
//	Copyright (C) 2024 VMware by Broadcom
//
//	@filename:
//		CXformInnerJoinCommutativity.h
//
//	@doc:
//		Transform inner join by commutativity
//---------------------------------------------------------------------------
#ifndef GPOPT_CXformInnerJoinCommutativity_H
#define GPOPT_CXformInnerJoinCommutativity_H

#include "gpos/base.h"

#include "gpopt/xforms/CXformExploration.h"

namespace gpopt
{
using namespace gpos;

//---------------------------------------------------------------------------
//	@class:
//		CXformInnerJoinCommutativity
//
//	@doc:
//		Commutative transformation of join
//
//---------------------------------------------------------------------------
class CXformInnerJoinCommutativity : public CXformExploration
{
private:
	// private copy ctor
	CXformInnerJoinCommutativity(const CXformInnerJoinCommutativity &);

public:
	// ctor
	explicit CXformInnerJoinCommutativity(CMemoryPool *mp);

	// dtor
	virtual ~CXformInnerJoinCommutativity()
	{
	}

	// ident accessors
	virtual EXformId
	Exfid() const
	{
		return ExfInnerJoinCommutativity;
	}

	// return a string for xform name
	virtual const CHAR *
	SzId() const
	{
		return "CXformInnerJoinCommutativity";
	}

	// compatibility function
	virtual BOOL FCompatible(CXform::EXformId exfid);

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

};	// class CXformInnerJoinCommutativity

}  // namespace gpopt


#endif	// !GPOPT_CXformInnerJoinCommutativity_H

// EOF

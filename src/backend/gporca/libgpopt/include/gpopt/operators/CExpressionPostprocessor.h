//---------------------------------------------------------------------------
//	Greenplum Database
//	Copyright (C) 2024 VMware by Broadcom
//
//	@filename:
//		CExpressionPostprocessor.h
//
//	@doc:
//		Expression tree postprocessing routines, needed to prepare an output
//		physical expression after optimization
//
//---------------------------------------------------------------------------
#ifndef GPOPT_CExpressionPostprocessor_H
#define GPOPT_CExpressionPostprocessor_H

#include "gpos/base.h"

#include "gpopt/base/CUtils.h"
#include "gpopt/operators/CExpression.h"

namespace gpopt
{
using namespace gpos;

//---------------------------------------------------------------------------
//	@class:
//		CExpressionPostprocessor
//
//	@doc:
//		Expression preprocessing routines
//
//---------------------------------------------------------------------------
class CExpressionPostprocessor
{
private:
	// ensure plan does not contain cross slice subplan CTE.
	static CExpression *PexprAssertHasNoCrossSliceSubplanCTE(
		CExpression *pexpr);

	// private ctor
	CExpressionPostprocessor();

	// private dtor
	virtual ~CExpressionPostprocessor();

	// private copy ctor
	CExpressionPostprocessor(const CExpressionPostprocessor &);

public:
	// main driver
	static CExpression *PexprPostprocess(CMemoryPool *mp, CExpression *pexpr);

};	// class CExpressionPostprocessor
}  // namespace gpopt


#endif	// !GPOPT_CExpressionPostprocessor_H

// EOF

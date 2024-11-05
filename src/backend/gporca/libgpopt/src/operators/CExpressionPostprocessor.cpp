//---------------------------------------------------------------------------
//	Greenplum Database
//	Copyright (C) 2024 VMware by Broadcom
//
//	@filename:
//		CExpressionPostprocessor.cpp
//
//	@doc:
//		Expression tree postprocessing routines, needed to prepare an output
//		physical expression after optimization
//---------------------------------------------------------------------------

#include "gpopt/operators/CExpressionPostprocessor.h"

#include "gpos/base.h"
#include "gpos/common/CAutoTimer.h"

#include "gpopt/exception.h"
#include "gpopt/operators/CPhysicalCTEConsumer.h"
#include "gpopt/operators/CPhysicalCTEProducer.h"


using namespace gpopt;


// Recursively check for consumer CTE with a subplan and motion in between
static bool
HasCorrelatedJoinWithMotion(ULONG cteid, CExpression *pexpr, ULONG &motionCount,
							ULONG &subplanCount)
{
	if (pexpr->Pop()->Eopid() == COperator::EopPhysicalCTEConsumer)
	{
		// Base case:
		//
		// Found the corresponding CTE consumer.  Was there a motion and a
		// subplan, too?
		if (motionCount > 0 && subplanCount > 0 &&
			cteid == CPhysicalCTEConsumer::PopConvert(pexpr->Pop())->UlCTEId())
		{
			return true;
		}

		return false;
	}

	// increment counts for operators seen in path to CTE consumer
	if (CUtils::FCorrelatedNLJoin(pexpr->Pop()))
	{
		subplanCount += 1;
	}

	if (CUtils::FPhysicalMotion(pexpr->Pop()))
	{
		motionCount += 1;
	}

	// Recursive case:
	//
	// Check the children for the CTE consumer
	ULONG arity = pexpr->Arity();
	for (ULONG i = 0; i < arity; i++)
	{
		if (HasCorrelatedJoinWithMotion(cteid, (*pexpr)[i], motionCount,
										subplanCount))
		{
			return true;
		}
	}

	// decrement counts if operator not seen in path to CTE consumer
	if (CUtils::FCorrelatedNLJoin(pexpr->Pop()))
	{
		subplanCount -= 1;
	}

	if (CUtils::FPhysicalMotion(pexpr->Pop()))
	{
		motionCount -= 1;
	}

	return false;
}


// Check if plan has cross-slice subplan CTE
//
// There is a known bug in 6X postprocessing cdbmutate that fails to identify
// cross-slice CTE using subplan node.  In such cases, the result plan will
// fail during execution with either "file not found" or writer hang on readers
// that never respond.
//
// This postprocessing step ensure that the optimized plan does not contain
// such a plan.  If it does, then an assertion is raised causing a fall back to
// PLANNER.
CExpression *
CExpressionPostprocessor::PexprAssertHasNoCrossSliceSubplanCTE(
	CExpression *pexpr)
{
	// protect against stack overflow during recursion
	GPOS_CHECK_STACK_SIZE;

	// The optimized output plan is NULL if it's a fallback.
	if (NULL == pexpr)
	{
		return NULL;
	}

	if (pexpr->Pop()->Eopid() == COperator::EopPhysicalSequence)
	{
		// 1) get producer id from first child
		if ((*pexpr)[0]->Pop()->Eopid() != COperator::EopPhysicalCTEProducer)
		{
			// no producer id, then this isn't a CTE sequence
			return pexpr;
		}

		ULONG cteid =
			CPhysicalCTEProducer::PopConvert((*pexpr)[0]->Pop())->UlCTEId();

		// 2) search for correspoinding consumer id in later child
		//     a) check for correlated NLJ
		//     b) check for motion
		ULONG arity = pexpr->Arity();
		for (ULONG i = 1; i < arity; i++)
		{
			ULONG motionCount = 0;
			ULONG subplanCount = 0;

			if (HasCorrelatedJoinWithMotion(cteid, (*pexpr)[i], motionCount,
											subplanCount))
			{
				GPOS_RAISE(gpopt::ExmaGPOPT, gpopt::ExmiIllegalPlanFound,
						   GPOS_WSZ_LIT("subplan with cross-slice CTE"));

				// bad plan, return NULL
				return NULL;
			}
		}
	}

	ULONG arity = pexpr->Arity();
	for (ULONG i = 0; i < arity; i++)
	{
		if (NULL == PexprAssertHasNoCrossSliceSubplanCTE((*pexpr)[i]))
		{
			// bad plan, return NULL
			return NULL;
		}
	}

	return pexpr;
}

// main driver, post-processing of output physical expression
CExpression *
CExpressionPostprocessor::PexprPostprocess(CMemoryPool *mp GPOS_UNUSED,
										   CExpression *pexpr)
{
	if (GPOS_FTRACE(EopttraceDisablePostprocessor))
	{
		return pexpr;
	}

	CAutoTimer at("\n[OPT]: Expression Postprocessing Time",
				  GPOS_FTRACE(EopttracePrintOptimizationStatistics));

	// ensure plan does not contain cross slice subplan CTE.
	CExpression *pexprHasNoCrossCliseSubplanCTE =
		PexprAssertHasNoCrossSliceSubplanCTE(pexpr);

	return pexprHasNoCrossCliseSubplanCTE;
}

// EOF

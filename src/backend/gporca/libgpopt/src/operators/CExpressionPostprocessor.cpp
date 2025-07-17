//---------------------------------------------------------------------------
//	Greenplum Database
//	Copyright (C) 2025 VMware by Broadcom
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
HasCorrelatedJoinWithNoMotion(ULONG cteid, CExpression *pexpr, BOOL hasMotion,
							  BOOL isUnderSubplan)
{
	if (pexpr->Pop()->Eopid() == COperator::EopPhysicalCTEConsumer)
	{
		// Base case:
		//
		// Found the corresponding CTE consumer.  Was there no motion and a
		// subplan?
		if (!hasMotion && isUnderSubplan &&
			cteid == CPhysicalCTEConsumer::PopConvert(pexpr->Pop())->UlCTEId())
		{
			return true;
		}

		return false;
	}

	// update flags for operators seen in path to CTE consumer
	if (CUtils::FCorrelatedNLJoin(pexpr->Pop()))
	{
		GPOS_ASSERT(3 == pexpr->Arity());

		// set values for every subplan
		hasMotion = false;
		isUnderSubplan = true;

		// We only care about the inner child that gets translated into SubPlan
		if (HasCorrelatedJoinWithNoMotion(cteid, (*pexpr)[1], hasMotion,
										  isUnderSubplan))
		{
			return true;
		}

		// reset value for non-subplan node if no CTE-consumer
		isUnderSubplan = false;
	}

	if (CUtils::FPhysicalMotion(pexpr->Pop()))
	{
		hasMotion = true;
	}

	// Recursive case:
	//
	// Check the children for the CTE consumer
	ULONG arity = pexpr->Arity();
	for (ULONG i = 0; i < arity; i++)
	{
		if (HasCorrelatedJoinWithNoMotion(cteid, (*pexpr)[i], hasMotion,
										  isUnderSubplan))
		{
			return true;
		}
	}

	return false;
}


// Check if plan has subplan with CTE and no Motion
//
// In 6X, the executor expects CTE's in SubPlans(part of filter/targetlist) to
// have a Motion, so that when initializing exec dependency between producer
// and consumer the SharedScan node is directly reachable plan node.
// ORCA translates SubPlans as a filter or targetlist and in such cases if the
// Subplan with CTE doesn't have a Motion, the SharedScan plannode will never be
// traversed as part of ExecSliceDependencyNode() which leads to failure during
// execution with either "file not found" or writer hang on readers that never
// respond.
//
// This postprocessing step ensure that the optimized plan does not contain
// such a plan.  If it does, then an assertion is raised causing a fall back to
// PLANNER.
CExpression *
CExpressionPostprocessor::PexprAssertSubplanWithCTEHasMotion(CExpression *pexpr)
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

		// 2) search for corresponding consumer id in later child
		//     a) check for correlated NLJ
		//     b) check for missing motion
		ULONG arity = pexpr->Arity();
		for (ULONG i = 1; i < arity; i++)
		{
			if (HasCorrelatedJoinWithNoMotion(cteid, (*pexpr)[i],
											  false /* hasMotion*/,
											  false /* isUnderSubplan */))
			{
				GPOS_RAISE(
					gpopt::ExmaGPOPT, gpopt::ExmiIllegalPlanFound,
					GPOS_WSZ_LIT(
						"subplan with CTE and no motion. Enabling the optimizer_favor_join_over_subplan GUC will likely prevent this fallback by favoring a join plan, if such an alternative is available."));

				// bad plan, return NULL
				return NULL;
			}
		}
	}

	ULONG arity = pexpr->Arity();
	for (ULONG i = 0; i < arity; i++)
	{
		if (NULL == PexprAssertSubplanWithCTEHasMotion((*pexpr)[i]))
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

	// Walk through the physical plan expr and ensure plans that have subplans
	// with CTE, also have a motion.
	// If so, its a valid executable plan, return input plan else return NULL.
	CExpression *pexprfinal = PexprAssertSubplanWithCTEHasMotion(pexpr);

	return pexprfinal;
}

// EOF

package plugin

import (
	"errors"
	common "github.com/greenplum-db/gp-stream-server-plugin"
	"github.com/greenplum-db/gp-stream-server-plugin/transformer"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	gpss "github.com/pivotal/gp-stream-server"
	"reflect"
)

var _ = Describe("DefaultTransformerImpl test", func() {
	It("test get methods1", func() {
		path := "p"
		transformerFunc := func(ctx transformer.TransformContext) {}
		onInitFunc := func(ctx common.BaseContext) error { return nil }
		defaultTransformerImpl := &DefaultTransformerImpl{
			Path:      path,
			Transform: transformerFunc,
			OnInit:    onInitFunc,
		}
		Expect(defaultTransformerImpl.GetPath()).To(Equal(path))
		Expect(reflect.ValueOf(defaultTransformerImpl.GetTransformFunc()).Pointer()).
			To(Equal(reflect.ValueOf(transformerFunc).Pointer()))
		Expect(reflect.ValueOf(defaultTransformerImpl.GetOnInitFunc()).Pointer()).
			To(Equal(reflect.ValueOf(onInitFunc).Pointer()))
	})
})

var _ = Describe("BaseContextImpl test", func() {
	It("test get/set methods", func() {
		d := &BaseContextImpl{}
		Expect(d.GetLogger()).To(Equal(gpss.Glogger))

		properties := map[string]string{}
		properties["a"] = "b"
		d.SetProperties(properties)
		Expect(d.GetProperties()).To(Equal(properties))
	})
})

var _ = Describe("DefaultTransformerContextImpl test", func() {
	It("test get/set methods", func() {
		d := &DefaultTransformerContextImpl{}
		Expect(d.GetLogger()).To(Equal(gpss.Glogger))

		properties := map[string]string{}
		properties["a"] = "b"
		d.SetProperties(properties)
		Expect(d.GetProperties()).To(Equal(properties))

		input := []byte("input")
		d.SetInput(input)
		Expect(d.GetInput()).To(Equal(input))

		output := []byte("output")
		d.SetOutput(output)
		Expect(d.GetOutput()).To(Equal(output))

		d.SetTransformStatus(transformer.TransformStatusAccept)
		Expect(d.GetTransformStatus()).To(Equal(transformer.TransformStatus(transformer.TransformStatusAccept)))

		d.SetTransformStatus(transformer.TransformStatusReject)
		Expect(d.GetTransformStatus()).To(Equal(transformer.TransformStatus(transformer.TransformStatusReject)))

		d.SetTransformStatus(transformer.TransformStatusError)
		Expect(d.GetTransformStatus()).To(Equal(transformer.TransformStatus(transformer.TransformStatusError)))

		err := errors.New("test error")
		d.SetError(err)
		Expect(d.GetError()).To(Equal(err))
	})
})

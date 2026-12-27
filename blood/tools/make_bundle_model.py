#!/usr/bin/env python3
"""Makes a small stand-in for the model that sorts newsletters into bundles, with random weights.

The real one (multilingual-e5-small, 135 MB) isn't in the repository. This one has the same kinds of steps,
quantized the same way, and a tokenizer.json of the same form, so tests can compare Blood with Go without it.

    pip install onnx onnxruntime tokenizers==0.21.* sentencepiece
    make_bundle_model.py FOLDER            the one in blood/answers/data/bundle_model
    make_bundle_model.py FOLDER --big      with the real one's sizes, to measure the speed

It also writes tokens.json: the tokens Hugging Face's own tokenizer gives for some texts.
"""
import base64
import io
import json
import os
import sys

import numpy as np
import onnx
import sentencepiece
from onnx import TensorProto, helper, numpy_helper
from onnxruntime.quantization import QuantType, quantize_dynamic
from sentencepiece import sentencepiece_model_pb2
from tokenizers import AddedToken, Regex, Tokenizer, models, normalizers, pre_tokenizers, processors

folder, big = sys.argv[1], "--big" in sys.argv
os.makedirs(folder + "/onnx", exist_ok=True)

WIDTH = 384
LAYERS, HEADS, HEAD_WIDTH, FEED_FORWARD = (12, 12, 32, 1536) if big else (2, 2, 8, 32)
POSITIONS = 512 if big else 256
random = np.random.default_rng(7)

LINES = """The Weekly Desk: five stories you missed this week
Our autumn sale starts today, 30% off everything
Your order has shipped and will arrive on Thursday
Your verification code is 482913
Hi, are you free for dinner on Friday? Let me know
La newsletter di dicembre: novità, eventi e offerte
Il tuo pacco è stato consegnato, ci sentiamo stasera
Ihre Zahlung wurde erfolgreich verarbeitet
Les nouveautés du mois et nos offres exclusives
Últimas noticias y promociones de esta semana
今日は良い天気ですね
Привет, как дела сегодня""".split("\n")

TEXTS = LINES + [
    "query: This week in Rust: new releases, articles and events",
    "",
    " ",
    "  two   spaces  and a tab\there ",
    "ﬁne ﬂags, ① ½ Ａｂｃ ｶﾞ ㎏ …",
    "cafe\u0301 café nai\u0308ve",
    "emoji 🎉🎉 and 👩‍👩‍👧 end",
    "zero\u200bwidth soft\u00adhyphen no\u00a0break ideographic\u3000space",
    "line\nbreak\r\nand\u2028more",
    "▁already ▁marked▁here",
    "안녕하세요 여러분 ሰላም",
    "control \u0001\u0007 characters \ufeff end",
    "supercalifragilisticexpialidocious0123456789",
]


def tokenizer_file():
    trained = io.BytesIO()
    sentencepiece.SentencePieceTrainer.train(
        sentence_iterator=iter(LINES * 20), model_writer=trained, vocab_size=260, model_type="unigram",
        hard_vocab_limit=False, minloglevel=2)
    model = sentencepiece_model_pb2.ModelProto()
    model.ParseFromString(trained.getvalue())
    pieces = [("<s>", 0.0), ("<pad>", 0.0), ("</s>", 0.0), ("<unk>", 0.0)]
    pieces += [(piece.piece, piece.score) for piece in model.pieces if piece.type == 1]
    if big:
        pieces += [(f"made-up-{number}", -20.0 - number / 1e5) for number in range(250037 - len(pieces))]
    tokenizer = Tokenizer(models.Unigram(pieces, unk_id=3, byte_fallback=False))
    tokenizer.normalizer = normalizers.Sequence([
        normalizers.Precompiled(model.normalizer_spec.precompiled_charsmap),
        normalizers.Replace(Regex(" {2,}"), " ")])
    tokenizer.pre_tokenizer = pre_tokenizers.Metaspace(replacement="▁", prepend_scheme="always")
    tokenizer.post_processor = processors.TemplateProcessing(
        single="<s> $A </s>", pair="<s> $A </s> </s> $B </s>", special_tokens=[("<s>", 0), ("</s>", 2)])
    tokenizer.add_special_tokens([AddedToken(name, normalized=False) for name in ("<s>", "<pad>", "</s>", "<unk>")])
    tokenizer.save(folder + "/tokenizer.json", pretty=False)
    with open(folder + "/tokens.json", "w") as file:
        cases = [{"text": text, "ids": tokenizer.encode(text).ids} for text in TEXTS]
        file.write("[\n" + ",\n".join(json.dumps(case, ensure_ascii=False) for case in cases) + "\n]\n")
    return len(pieces)


class Graph:
    """The steps and weights of the model, in the order PyTorch's exporter gives them for BERT."""

    def __init__(self):
        self.nodes, self.weights, self.count = [], [], 0

    def weight(self, name, values):
        self.weights.append(numpy_helper.from_array(values, name))
        return name

    def number(self, value):
        self.count += 1
        return self.weight(f"number_{self.count}", np.array(value, np.float32))

    def integers(self, *values):
        self.count += 1
        return self.weight(f"integers_{self.count}", np.array(values, np.int64))

    def step(self, kind, *inputs, **attributes):
        self.count += 1
        name = f"{kind}_{self.count}"
        self.nodes.append(helper.make_node(kind, list(inputs), [name], name=name, **attributes))
        return name

    def constant(self, value):
        return self.step("Constant", value=numpy_helper.from_array(np.array(value, np.int64)))

    def random(self, name, *shape, scale):
        return self.weight(name, (random.standard_normal(shape) * scale).astype(np.float32))

    def linear(self, name, value, width_in, width_out):
        product = self.step("MatMul", value, self.random(name + ".weight", width_in, width_out, scale=width_in ** -0.5))
        return self.step("Add", self.random(name + ".bias", width_out, scale=0.1), product)

    def layer_norm(self, name, value):
        centered = self.step("Sub", value, self.step("ReduceMean", value, axes=[-1]))
        variance = self.step("ReduceMean", self.step("Pow", centered, self.number(2.0)), axes=[-1])
        divided = self.step("Div", centered, self.step("Sqrt", self.step("Add", variance, self.number(1e-12))))
        scaled = self.step("Mul", divided, self.weight(name + ".scale", np.ones(WIDTH, np.float32)))
        return self.step("Add", scaled, self.random(name + ".bias", WIDTH, scale=0.1))


def model_file(words):
    graph = Graph()
    shape = graph.step("Shape", "input_ids")
    length = graph.step("Gather", shape, graph.constant(1), axis=0)
    ends = graph.step("Unsqueeze", length, axes=[0])
    positions = graph.weight("position_ids", np.arange(POSITIONS, dtype=np.int64)[None])
    positions = graph.step("Slice", positions, graph.integers(0), ends, graph.integers(1), graph.integers(1))
    mask = graph.step("Unsqueeze", graph.step("Unsqueeze", "attention_mask", axes=[1]), axes=[2])
    mask = graph.step("Sub", graph.number(1.0), graph.step("Cast", mask, to=TensorProto.FLOAT))
    mask = graph.step("Mul", mask, graph.number(-3.4028234663852886e38))
    word = graph.step("Gather", graph.random("words", words, WIDTH, scale=1.0), "input_ids")
    kind = graph.step("Gather", graph.random("kinds", 2, WIDTH, scale=0.1), "token_type_ids")
    place = graph.step("Gather", graph.random("places", POSITIONS, WIDTH, scale=0.2), positions)
    value = graph.layer_norm("start.norm", graph.step("Add", graph.step("Add", word, kind), place))

    def in_heads(linear, order):
        batch = graph.step("Unsqueeze", graph.step("Gather", graph.step("Shape", linear), graph.constant(0), axis=0), axes=[0])
        tokens = graph.step("Unsqueeze", graph.step("Gather", graph.step("Shape", linear), graph.constant(1), axis=0), axes=[0])
        heads = graph.step("Concat", batch, tokens, graph.integers(HEADS), graph.integers(HEAD_WIDTH), axis=0)
        return graph.step("Transpose", graph.step("Reshape", linear, heads), perm=order)

    for layer in range(LAYERS):
        name, inner = f"layer.{layer}", HEADS * HEAD_WIDTH
        query = in_heads(graph.linear(name + ".query", value, WIDTH, inner), [0, 2, 1, 3])
        key = in_heads(graph.linear(name + ".key", value, WIDTH, inner), [0, 2, 3, 1])
        content = in_heads(graph.linear(name + ".value", value, WIDTH, inner), [0, 2, 1, 3])
        scores = graph.step("Div", graph.step("MatMul", query, key), graph.number(HEAD_WIDTH ** 0.5))
        shares = graph.step("Softmax", graph.step("Add", scores, mask), axis=-1)
        joined = graph.step("Transpose", graph.step("MatMul", shares, content), perm=[0, 2, 1, 3])
        joined = graph.step("Reshape", joined, graph.integers(0, -1, inner))
        attended = graph.linear(name + ".joined", joined, inner, WIDTH)
        value = graph.layer_norm(name + ".norm", graph.step("Add", attended, value))
        wide = graph.linear(name + ".wide", value, WIDTH, FEED_FORWARD)
        erf = graph.step("Erf", graph.step("Div", wide, graph.number(2 ** 0.5)))
        gelu = graph.step("Mul", graph.step("Mul", wide, graph.step("Add", erf, graph.number(1.0))), graph.number(0.5))
        narrow = graph.linear(name + ".narrow", gelu, FEED_FORWARD, WIDTH)
        value = graph.layer_norm(name + ".last_norm", graph.step("Add", narrow, value))
    graph.nodes[-1].output[0] = "last_hidden_state"

    inputs = [helper.make_tensor_value_info(name, TensorProto.INT64, ["batch", "tokens"])
              for name in ("input_ids", "attention_mask", "token_type_ids")]
    outputs = [helper.make_tensor_value_info("last_hidden_state", TensorProto.FLOAT, ["batch", "tokens", WIDTH])]
    model = helper.make_model(helper.make_graph(graph.nodes, "small", inputs, outputs, graph.weights),
                              opset_imports=[helper.make_opsetid("", 11)], ir_version=7)
    onnx.checker.check_model(model)
    full = folder + "/onnx/full.onnx"
    onnx.save(model, full)
    quantized = folder + "/onnx/model_quantized.onnx"
    quantize_dynamic(full, quantized, weight_type=QuantType.QInt8)
    os.remove(full)
    model = onnx.load(quantized)
    for weight in model.graph.initializer:
        weight.ClearField("data_location")  # Go's reader doesn't take it, even when it says that the data is here.
    onnx.save(model, quantized)


model_file(tokenizer_file())

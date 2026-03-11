<?php

require_once __DIR__ . '/../vendor/autoload.php';

use Twig\Environment;
use Twig\Lexer;
use Twig\Loader\ArrayLoader;
use Twig\Parser;
use Twig\Source;

// 测试模板
$templates = [
    'reduce_system_id' => '{{[0, 0]|reduce("system", "id")}}'
];

// 加载 diff_twig 目录中的所有模板
$twigDir = __DIR__ . '/twig-go/tests/diff_twig/';
$outputDir = __DIR__ . '/twig-go/tests/diff_ast/';


foreach ($templates as $name => $template) {
    // $inputFile = $twigDir . "/{$name}.twig";
    // $outputFile = $outputDir . "/{$name}.txt";
    // 将原始模板内容写入输出文件
    // file_put_contents($inputFile, $template);

    // 创建 Twig 环境
    $env = new Environment(new ArrayLoader([]));

    // 创建词法分析器
    $lexer = new Lexer($env);

    // 词法分析：模板 -> Token 流
    $stream = $lexer->tokenize(new Source($template, $name));

    // 语法分析：Token 流 -> AST
    $parser = new Parser($env);
    $ast = $parser->parse($stream);

    // 打印 AST
    // echo "=== AST ===\n";
    echo $ast;

    // ast 内容写入到输出文件
    // file_put_contents($outputFile, $ast);
}
